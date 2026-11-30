package agentes

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGrabadorGuardaEnOrdenYPurgaLoViejo(t *testing.T) {
	base := t.TempDir()
	ahora := time.Date(2026, 11, 27, 8, 5, 1, 0, time.Local)
	vieja := filepath.Join(base, "20261119-080000_job-viejo")
	reciente := filepath.Join(base, "20261121-080000_job-reciente")
	ajena := filepath.Join(base, "no-tocar")
	for _, d := range []string{vieja, reciente, ajena} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	ctx := ConGrabacion(context.Background(), base, "job-1", ahora)
	g := grabadorDe(ctx)
	if g == nil {
		t.Fatal("el contexto debía llevar grabador")
	}
	g.guardar("ct_login", []byte("a"), ahora)
	g.guardar("ct_ficha_Ana/../x", []byte("b"), ahora.Add(time.Second))
	for _, nombre := range []string{"001_080501_ct_login.jpg", "002_080502_ct_ficha_Ana____x.jpg"} {
		if _, err := os.Stat(filepath.Join(base, "20261127-080501_job-1", nombre)); err != nil {
			t.Errorf("falta %s: %v", nombre, err)
		}
	}
	if _, err := os.Stat(vieja); !os.IsNotExist(err) {
		t.Error("la grabación de más de 7 días debía borrarse")
	}
	for _, d := range []string{reciente, ajena} {
		if _, err := os.Stat(d); err != nil {
			t.Errorf("%s no debía borrarse: %v", d, err)
		}
	}
}

// Sin grabador (corridas programadas) o con la carpeta inservible, nada falla.
func TestMovimientoSinGrabadorOConDiscoRoto(t *testing.T) {
	registrarMovimiento(context.Background(), context.Background(), "x")
	archivo := filepath.Join(t.TempDir(), "es-un-archivo")
	if err := os.WriteFile(archivo, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := ConGrabacion(context.Background(), archivo, "job", time.Now())
	grabadorDe(ctx).guardar("x", []byte("a"), time.Now())
	registrarMovimiento(ctx, context.Background(), "x") // pestaña sin navegador: no hace nada
}
