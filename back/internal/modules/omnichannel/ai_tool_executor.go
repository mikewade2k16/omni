package omnichannel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/secretbox"
)

// aiToolCallResult e o resultado de uma ferramenta pedida pelo modelo dentro do loop do
// cerebro. Ele volta ao prompt como DADO NAO CONFIAVEL; nunca carrega credencial.
type aiToolCallResult struct {
	OK               bool            `json:"ok"`
	CallID           string          `json:"callId"`
	ToolID           string          `json:"toolId"`
	Operation        string          `json:"operation"`
	Status           string          `json:"status"`
	ApprovalRequired bool            `json:"approvalRequired,omitempty"`
	Output           json.RawMessage `json:"output"`
	ErrorCode        string          `json:"errorCode,omitempty"`
	LatencyMS        int             `json:"latencyMs"`
}

// aiToolCallInput identifica uma chamada de ferramenta do dispatch em andamento.
type aiToolCallInput struct {
	DispatchID string
	Generation int64
	BindingID  string
	CallID     string
	Operation  string
	Arguments  json.RawMessage
}

// aiToolExecutor executa no proprio processo as ferramentas autorizadas para o agente.
// As regras sao as mesmas do antigo gateway HTTP do n8n: binding habilitado, operacao
// permitida, argumentos e saida validados por schema, aprovacao humana para modos que
// nao sejam somente leitura, auditoria e idempotencia por call_id.
type aiToolExecutor struct {
	box      *secretbox.Box
	store    *Store
	registry *AIToolRegistry
}

func newAIToolExecutor(box *secretbox.Box, store *Store, registry *AIToolRegistry) *aiToolExecutor {
	if store == nil {
		return nil
	}
	return &aiToolExecutor{box: box, store: store, registry: registry}
}

// aiToolCallID e deterministico por dispatch+geracao+pedido: um retry do worker com o
// mesmo pedido reaproveita o run ja gravado, e um pedido diferente vira outra chamada.
func aiToolCallID(dispatchID string, generation int64, toolID, operation string, arguments json.RawMessage) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{dispatchID, strconv.FormatInt(generation, 10),
		toolID, operation, string(arguments)}, "\n")))
	return "native:" + hex.EncodeToString(sum[:16])
}

// Execute roda uma chamada. Falhas viram resultado com errorCode (o modelo decide o que
// fazer); somente erro de infraestrutura do banco e devolvido como error.
func (e *aiToolExecutor) Execute(ctx context.Context, accountID string, in aiToolCallInput) (aiToolCallResult, error) {
	denied := func(toolID, code string) aiToolCallResult {
		return aiToolCallResult{CallID: in.CallID, ToolID: toolID, Operation: in.Operation,
			Status: "denied", ErrorCode: code, Output: json.RawMessage(`{}`)}
	}
	if e == nil || e.store == nil {
		return denied("", "tool_executor_unavailable"), nil
	}
	binding, err := e.store.GetAIToolBindingForCall(ctx, accountID, in.DispatchID, in.Generation, in.BindingID)
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrAIToolDenied) {
		return denied("", "tool_not_found"), nil
	}
	if err != nil {
		return aiToolCallResult{}, err
	}
	if !binding.IsEnabled || !containsAIToolOperation(binding.AllowedOperations, in.Operation) {
		e.auditDenied(ctx, binding, in, "binding_disabled_or_operation_denied")
		return denied(binding.ToolID, "operation_denied"), nil
	}
	if err := validateAIToolArguments(binding.InputSchema, in.Arguments); err != nil {
		e.auditDenied(ctx, binding, in, "arguments_invalid")
		return denied(binding.ToolID, "arguments_invalid"), nil
	}
	run, existing, err := e.store.ClaimAIToolRun(ctx, binding, in.CallID, in.Operation,
		maskAIToolJSON(in.Arguments, maxAIToolArgumentsBytes))
	if errors.Is(err, ErrConflict) {
		return denied(binding.ToolID, "tool_call_conflict"), nil
	}
	if err != nil {
		return aiToolCallResult{}, err
	}
	if existing && run.Status != "approved" {
		return existingAIToolRunResult(binding, in, run), nil
	}
	if run.Status == "denied" {
		_ = e.store.AuditAIToolEvent(ctx, binding, "AI_TOOL_DENIED", in.CallID, in.Operation, run.Error)
		return aiToolCallResult{CallID: in.CallID, ToolID: binding.ToolID, Operation: in.Operation,
			Status: run.Status, ErrorCode: run.Error, Output: run.OutputMasked}, nil
	}
	if binding.Mode != "read" && run.Status != "approved" {
		return e.requestApproval(ctx, binding, run, in)
	}
	return e.run(ctx, accountID, binding, run, in), nil
}

func (e *aiToolExecutor) requestApproval(ctx context.Context, binding aiToolBindingExecution,
	run aiToolRunRecord, in aiToolCallInput) (aiToolCallResult, error) {
	if e.box == nil {
		e.finishFailure(ctx, binding, run.ID, in, "approval_persist_failed", false)
		return aiToolCallResult{CallID: in.CallID, ToolID: binding.ToolID, Operation: in.Operation,
			Status: "failed", ErrorCode: "approval_persist_failed", Output: json.RawMessage(`{}`)}, nil
	}
	ciphertext, err := e.box.Encrypt(string(in.Arguments))
	if err != nil || e.store.CreateAIToolApproval(ctx, binding, run.ID, in.CallID, in.Operation, ciphertext) != nil {
		e.finishFailure(ctx, binding, run.ID, in, "approval_persist_failed", false)
		return aiToolCallResult{CallID: in.CallID, ToolID: binding.ToolID, Operation: in.Operation,
			Status: "failed", ErrorCode: "approval_persist_failed", Output: json.RawMessage(`{}`)}, nil
	}
	_ = e.store.AuditAIToolEvent(ctx, binding, "AI_TOOL_APPROVAL_REQUESTED", in.CallID, in.Operation, "approval_required")
	return aiToolCallResult{CallID: in.CallID, ToolID: binding.ToolID, Operation: in.Operation,
		Status: "requested", ApprovalRequired: true, ErrorCode: "approval_required",
		Output: json.RawMessage(`{"approvalRequired":true}`)}, nil
}

func (e *aiToolExecutor) run(ctx context.Context, accountID string, binding aiToolBindingExecution,
	run aiToolRunRecord, in aiToolCallInput) aiToolCallResult {
	failed := func(status, code string, latency int) aiToolCallResult {
		return aiToolCallResult{CallID: in.CallID, ToolID: binding.ToolID, Operation: in.Operation,
			Status: status, ErrorCode: code, LatencyMS: latency, Output: json.RawMessage(`{}`)}
	}
	if err := e.store.StartAIToolRun(ctx, accountID, run.ID); err != nil {
		return failed("failed", "tool_call_in_progress", 0)
	}
	_ = e.store.AuditAIToolEvent(ctx, binding, "AI_TOOL_REQUESTED", in.CallID, in.Operation, "")
	var handler AIToolHandler
	var ok bool
	if e.registry != nil {
		handler, ok = e.registry.resolve(binding.ToolID)
	}
	if !ok {
		e.finishFailure(ctx, binding, run.ID, in, "tool_not_registered", false)
		return failed("failed", "tool_not_registered", 0)
	}
	start := time.Now()
	callCtx, cancel := context.WithTimeout(ctx, time.Duration(binding.TimeoutMS)*time.Millisecond)
	defer cancel()
	output, execErr := handler(callCtx, AIToolInvocation{AccountID: binding.AccountID,
		ConversationID: binding.ConversationID, DispatchID: binding.DispatchID, Generation: binding.Generation,
		AgentID: binding.AgentID, ToolID: binding.ToolID, Operation: in.Operation, Arguments: in.Arguments})
	latency := toolCallLatencyMS(start)
	if execErr != nil {
		timeout := errors.Is(execErr, context.DeadlineExceeded) || errors.Is(callCtx.Err(), context.DeadlineExceeded)
		if timeout {
			e.finishFailure(ctx, binding, run.ID, in, "tool_timeout", true)
			return failed("timeout", "tool_timeout", latency)
		}
		e.finishFailure(ctx, binding, run.ID, in, "tool_failed", false)
		return failed("failed", "tool_failed", latency)
	}
	if err := validateAIToolArguments(binding.OutputSchema, output); err != nil {
		e.finishFailure(ctx, binding, run.ID, in, "output_schema_invalid", false)
		return failed("failed", "output_schema_invalid", latency)
	}
	outputMasked := maskAIToolJSON(output, maxAIToolOutputBytes)
	if err := e.store.FinishAIToolRun(ctx, accountID, run.ID, "completed", outputMasked, latency, ""); err != nil {
		return failed("failed", "tool_audit_failed", latency)
	}
	_ = e.store.AuditAIToolEvent(ctx, binding, "AI_TOOL_COMPLETED", in.CallID, in.Operation, "")
	return aiToolCallResult{OK: true, CallID: in.CallID, ToolID: binding.ToolID, Operation: in.Operation,
		Status: "completed", Output: outputMasked, LatencyMS: latency}
}

func existingAIToolRunResult(binding aiToolBindingExecution, in aiToolCallInput, run aiToolRunRecord) aiToolCallResult {
	if run.Status == "requested" && binding.Mode != "read" {
		return aiToolCallResult{CallID: in.CallID, ToolID: binding.ToolID, Operation: run.Operation,
			Status: "requested", ApprovalRequired: true, ErrorCode: "approval_required",
			Output: json.RawMessage(`{"approvalRequired":true}`)}
	}
	if run.Status == "requested" || run.Status == "running" {
		return aiToolCallResult{CallID: in.CallID, ToolID: binding.ToolID, Operation: run.Operation,
			Status: "failed", ErrorCode: "tool_call_in_progress", Output: json.RawMessage(`{}`)}
	}
	return aiToolCallResult{OK: run.Status == "completed", CallID: in.CallID, ToolID: binding.ToolID,
		Operation: run.Operation, Status: run.Status, ErrorCode: run.Error, Output: run.OutputMasked,
		LatencyMS: run.LatencyMS}
}

func (e *aiToolExecutor) auditDenied(ctx context.Context, binding aiToolBindingExecution, in aiToolCallInput, code string) {
	payload, _ := json.Marshal(map[string]any{"dispatchId": in.DispatchID, "generation": in.Generation,
		"bindingId": in.BindingID, "callId": in.CallID, "operation": in.Operation, "code": code})
	_ = e.store.InsertAudit(ctx, binding.AccountID, "", binding.ConversationID, "", "AI_TOOL_DENIED", payload)
}

func (e *aiToolExecutor) finishFailure(ctx context.Context, binding aiToolBindingExecution, runID string,
	in aiToolCallInput, code string, timeout bool) {
	status, event := "failed", "AI_TOOL_FAILED"
	if timeout {
		status, event = "timeout", "AI_TOOL_TIMEOUT"
	}
	_ = e.store.FinishAIToolRun(ctx, binding.AccountID, runID, status, json.RawMessage(`{}`), 0, code)
	_ = e.store.AuditAIToolEvent(ctx, binding, event, in.CallID, in.Operation, code)
}

func containsAIToolOperation(operations []string, operation string) bool {
	for _, candidate := range operations {
		if strings.TrimSpace(candidate) == operation {
			return true
		}
	}
	return false
}
