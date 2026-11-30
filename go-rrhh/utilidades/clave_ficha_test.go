package utilidades

import "testing"

func TestClaveFichaNormalizacion(t *testing.T) {
	baseA := "https://empresa.co.computrabajo.com/Company/MatchCvDetail/MatchDetail?cf=2&ims=PER123&oi=OF99"
	baseB := "  HTTPS://EMPRESA.CO.COMPUTRABAJO.COM/company/matchcvdetail/matchdetail/?oi=OF99&ims=PER123&cf=9#top "

	if gotA, gotB := ClaveFicha(baseA), ClaveFicha(baseB); gotA != gotB {
		t.Fatalf("las variantes deben producir la misma clave: %q vs %q", gotA, gotB)
	}
	if got := ClaveFicha(baseA); got != "/company/matchcvdetail/matchdetail?oi=OF99&ims=PER123" {
		t.Fatalf("clave inesperada: %q", got)
	}

	// Token ims conserva sensibilidad a mayúsculas/minúsculas.
	otra := "https://empresa.co.computrabajo.com/Company/MatchCvDetail/MatchDetail?oi=OF99&ims=per123"
	if ClaveFicha(baseA) == ClaveFicha(otra) {
		t.Fatal("ims con distinto case debe diferenciarse")
	}

	// Correo normalizado.
	if got := ClaveFicha("  CORREO:AbCd1234  "); got != "correo:abcd1234" {
		t.Fatalf("clave correo inesperada: %q", got)
	}

	// URL sin ims normaliza esquema, host y quita fragmento.
	sinIMS1 := "HTTPS://X.COM/Detail/123/#sec"
	sinIMS2 := "https://x.com/Detail/123"
	if ClaveFicha(sinIMS1) != ClaveFicha(sinIMS2) {
		t.Fatalf("URLs sin ims equivalentes difieren: %q vs %q", ClaveFicha(sinIMS1), ClaveFicha(sinIMS2))
	}

	if ClaveFicha("   ") != "" || HashClaveFicha("   ") != "" {
		t.Fatal("entrada vacía debe devolver vacío")
	}
}

func TestHashClaveFichaDeterminista(t *testing.T) {
	u1 := "https://empresa.co.computrabajo.com/Company/MatchCvDetail/MatchDetail?oi=1&ims=2&cf=A"
	u2 := "https://empresa.co.computrabajo.com/company/matchcvdetail/matchdetail?ims=2&oi=1&cf=B"
	h1, h2 := HashClaveFicha(u1), HashClaveFicha(u2)
	if len(h1) != 64 || h1 != h2 {
		t.Fatalf("hashes deben medir 64 y coincidir: %q vs %q", h1, h2)
	}
	if HashTextoNormalizado("  correo:ABC ") != HashClaveFicha("CORREO:abc") {
		t.Fatal("hash de texto normalizado para correo debe coincidir con backfill")
	}
}
