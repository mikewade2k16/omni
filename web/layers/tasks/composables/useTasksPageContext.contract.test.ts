import { fileURLToPath } from 'node:url'
import ts from 'typescript'
import { describe, expect, it } from 'vitest'

describe('contrato do contexto de Tasks', () => {
  it('retorna somente referencias declaradas, evitando ReferenceError ao abrir a pagina', () => {
    const path = fileURLToPath(new URL('./useTasksPageContext.ts', import.meta.url))
    const program = ts.createProgram([path], { noResolve: true, noLib: true })
    const checker = program.getTypeChecker()
    const source = program.getSourceFile(path)!
    const context = source.statements.find(
      (statement): statement is ts.FunctionDeclaration =>
        ts.isFunctionDeclaration(statement) && statement.name?.text === 'useTasksPageContext',
    )!
    const result = context.body!.statements.find(ts.isReturnStatement)!
    expect(result.expression && ts.isObjectLiteralExpression(result.expression)).toBe(true)
    const properties = (result.expression as ts.ObjectLiteralExpression).properties
    const missing = properties
      .filter(ts.isShorthandPropertyAssignment)
      .filter((property) => !checker.getShorthandAssignmentValueSymbol(property))
      .map((property) => property.name.text)

    expect(missing).toEqual([])
  })
})
