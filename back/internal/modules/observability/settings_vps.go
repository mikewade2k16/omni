package observability

import "strings"

const settingsKeyVPS = "vpsReports"

// VPSReportSettings agenda o supervisor do host; nao altera o semanal de performance.
type VPSReportSettings struct {
	Enabled       bool     `json:"enabled"`
	Morning       string   `json:"morning"`
	Evening       string   `json:"evening"`
	Timezone      string   `json:"timezone"`
	WeeklyEnabled bool     `json:"weeklyEnabled"`
	Weekday       int      `json:"weekday"` // 0=domingo, igual ao relatorio existente
	WeeklyTime    string   `json:"weeklyTime"`
	Recipients    []string `json:"recipients"`
}

func defaultVPSReportSettings() VPSReportSettings {
	return VPSReportSettings{Enabled: true, Morning: "07:00", Evening: "22:00",
		Timezone: "America/Maceio", WeeklyEnabled: true, Weekday: 1,
		WeeklyTime: "08:00", Recipients: []string{}}
}

func validateVPSReportSettings(in VPSReportSettings) (VPSReportSettings, fieldErrors) {
	out, f := in, fieldErrors{}
	out.Morning, out.Evening = strings.TrimSpace(in.Morning), strings.TrimSpace(in.Evening)
	out.WeeklyTime, out.Timezone = strings.TrimSpace(in.WeeklyTime), strings.TrimSpace(in.Timezone)
	for field, clock := range map[string]string{"morning": out.Morning, "evening": out.Evening, "weeklyTime": out.WeeklyTime} {
		if !clockPattern.MatchString(clock) {
			f.add(field, "Informe um horário válido (HH:MM).")
		}
	}
	if out.Morning >= out.Evening {
		f.add("evening", "O resumo noturno deve ocorrer depois do resumo da manhã.")
	}
	if out.Weekday < 0 || out.Weekday > 6 {
		f.add("weekday", "Informe de 0 (domingo) a 6 (sábado).")
	}
	validateTimezone(f, "timezone", out.Timezone)
	out.Recipients = normalizeRecipients(f, "recipients", in.Recipients)
	return out, f
}
