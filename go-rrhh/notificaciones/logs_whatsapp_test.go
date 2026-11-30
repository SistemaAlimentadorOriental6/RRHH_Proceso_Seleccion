package notificaciones

import (
	"strings"
	"testing"
)

func TestLogsWhatsAppSinTelefonos(t *testing.T) {
	if got := enmascarar("573001112233"); got != "***2233" {
		t.Fatalf("enmascarar = %q", got)
	}
	cuerpo := `{"contacts":[{"input":"573001112233","wa_id":"573001112233"}],"x":"` + strings.Repeat("a", 500) + `"}`
	got := cuerpoParaLog([]byte(cuerpo))
	if strings.Contains(got, "5730011") || len([]rune(got)) > 200 {
		t.Fatalf("cuerpoParaLog = %q", got)
	}
}
