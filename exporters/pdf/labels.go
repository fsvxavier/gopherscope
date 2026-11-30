// File labels.go holds the labels of the PDF in pt-BR, en-US and es-ES, with the keys of the DOCX of RFC-0011 §5 R4, so the two
// formats say the same things (R5 "o mesmo conteúdo do DOCX").

package pdf

// labelsByLang are the labels of each language. "page" is a format with the page number and the total, "página %d de %d".
var labelsByLang = map[string]map[string]string{
	"pt-BR": {
		"report": "Relatório GopherScope", "service": "Serviço", "date": "Data da sessão",
		"notice":  "Documento interno: contém detalhes internos do serviço. Não o envie para fora da equipe.",
		"summary": "Resumo", "counts": "Problemas por severidade",
		"severity.critical": "Crítica", "severity.high": "Alta", "severity.medium": "Média", "severity.low": "Baixa", "severity.info": "Informativa",
		"findings": "Problemas", "empty": "Nenhum problema encontrado.", "profiles": "Perfis", "profiles_none": "Nenhum perfil coletado.",
		"no_table": "Sem tabela: o perfil não traz quadros.", "code": "Código", "severity": "Severidade", "confidence": "Confiança",
		"confidence.high": "confiança alta", "confidence.medium": "confiança média", "confidence.low": "confiança baixa",
		"function": "Função", "location": "Arquivo:linha", "evidence": "Evidência", "threshold": "limiar", "why": "Por que importa",
		"fix": "Como corrigir", "stack": "Pilha, da folha ao código do usuário", "own": "Próprio", "own_pct": "Próprio %",
		"cum": "Acumulado", "cum_pct": "Acumulado %", "origin": "Origem", "page": "página %d de %d",
	},
	"en-US": {
		"report": "GopherScope report", "service": "Service", "date": "Session date",
		"notice":  "Internal document: it contains internal details of the service. Do not send it outside the team.",
		"summary": "Summary", "counts": "Problems by severity",
		"severity.critical": "Critical", "severity.high": "High", "severity.medium": "Medium", "severity.low": "Low", "severity.info": "Info",
		"findings": "Problems", "empty": "No problem found.", "profiles": "Profiles", "profiles_none": "No profile collected.",
		"no_table": "No table: the profile has no frames.", "code": "Code", "severity": "Severity", "confidence": "Confidence",
		"confidence.high": "high confidence", "confidence.medium": "medium confidence", "confidence.low": "low confidence",
		"function": "Function", "location": "File:line", "evidence": "Evidence", "threshold": "threshold", "why": "Why it matters",
		"fix": "How to fix", "stack": "Stack, from the leaf to the user code", "own": "Own", "own_pct": "Own %",
		"cum": "Cumulative", "cum_pct": "Cumulative %", "origin": "Origin", "page": "page %d of %d",
	},
	"es-ES": {
		"report": "Informe GopherScope", "service": "Servicio", "date": "Fecha de la sesión",
		"notice":  "Documento interno: contiene detalles internos del servicio. No lo envíe fuera del equipo.",
		"summary": "Resumen", "counts": "Problemas por severidad",
		"severity.critical": "Crítica", "severity.high": "Alta", "severity.medium": "Media", "severity.low": "Baja", "severity.info": "Informativa",
		"findings": "Problemas", "empty": "Ningún problema encontrado.", "profiles": "Perfiles", "profiles_none": "Ningún perfil recogido.",
		"no_table": "Sin tabla: el perfil no trae marcos.", "code": "Código", "severity": "Severidad", "confidence": "Confianza",
		"confidence.high": "confianza alta", "confidence.medium": "confianza media", "confidence.low": "confianza baja",
		"function": "Función", "location": "Archivo:línea", "evidence": "Evidencia", "threshold": "umbral", "why": "Por qué importa",
		"fix": "Cómo corregir", "stack": "Pila, de la hoja al código del usuario", "own": "Propio", "own_pct": "Propio %",
		"cum": "Acumulado", "cum_pct": "Acumulado %", "origin": "Origen", "page": "página %d de %d",
	},
}

// resolve returns lang when the package has its labels, and pt-BR otherwise, as the DOCX does.
func resolve(lang string) string {
	if _, ok := labelsByLang[lang]; ok {
		return lang
	}
	return "pt-BR"
}

// labelsOf returns the labels of lang, pt-BR when lang has none.
func labelsOf(lang string) map[string]string { return labelsByLang[resolve(lang)] }
