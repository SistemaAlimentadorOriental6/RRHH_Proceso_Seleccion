package almacen

import (
	"context"
	"database/sql/driver"
	"strings"
	"testing"
	"time"

	"go-rrhh/modelos"
)

func TestProximoReintentoTecnicoBackoff(t *testing.T) {
	base := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)

	p1 := ProximoReintentoTecnico(1, base)
	if p1 == nil || p1.Sub(base) != 10*time.Minute {
		t.Fatalf("intento 1 debía programar +10m, got %v", p1)
	}
	p2 := ProximoReintentoTecnico(2, base)
	if p2 == nil || p2.Sub(base) != 1*time.Hour {
		t.Fatalf("intento 2 debía programar +1h, got %v", p2)
	}
	p3 := ProximoReintentoTecnico(MaxReintentosTecnicos, base)
	if p3 != nil {
		t.Fatalf("al alcanzar MaxReintentosTecnicos no debe programar más reintentos, got %v", p3)
	}
}

func TestCalcularEstadoReintento(t *testing.T) {
	ahora := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)

	// Error transitorio incrementa contador y programa backoff.
	tipo, reint, prox := calcularEstadoReintento(&modelos.Candidato{ErrorProceso: "falló RUNT"}, 0, ahora)
	if !tipo.Valid || tipo.String != modelos.TipoErrorTransitorio || reint != 1 || !prox.Valid {
		t.Fatalf("transitorio inesperado: tipo=%+v reint=%d prox=%+v", tipo, reint, prox)
	}

	// Error determinista de datos va a datos_revision sin bucle ni contador técnico.
	tipo, reint, prox = calcularEstadoReintento(&modelos.Candidato{
		ErrorProceso:     "RUNT apellido no coincide",
		TipoErrorProceso: modelos.TipoErrorDatosRevision,
	}, 2, ahora)
	if !tipo.Valid || tipo.String != modelos.TipoErrorDatosRevision || reint != 0 || prox.Valid {
		t.Fatalf("datos_revision inesperado: tipo=%+v reint=%d prox=%+v", tipo, reint, prox)
	}

	// Sin error limpia todo.
	tipo, reint, prox = calcularEstadoReintento(&modelos.Candidato{}, 2, ahora)
	if tipo.Valid || reint != 0 || prox.Valid {
		t.Fatalf("sin error debe limpiar reintentos: tipo=%+v reint=%d prox=%+v", tipo, reint, prox)
	}
}

func TestValidacionesVigentesDePersonaCrossVacante(t *testing.T) {
	valAdres, _ := nuevoID()
	valAdresVieja, _ := nuevoID()
	valRunt, _ := nuevoID()
	postID, _ := nuevoID()
	tNueva := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	tVieja := tNueva.Add(-48 * time.Hour)

	a, _ := nuevoAlmacenStub(t,
		func(q string, args []driver.NamedValue) (consultaStub, error) {
			if strings.Contains(q, "SELECT id FROM ofertas WHERE id_computrabajo") {
				return consultaStub{cols: []string{"id"}, rows: [][]driver.Value{{[]byte("1234567890123456")}}}, nil
			}
			if strings.Contains(q, "FROM validaciones v") {
				return consultaStub{
					cols: []string{"id", "postulacion_id", "id_computrabajo", "fuente_codigo", "resultado", "codigo_estado", "detalle", "datos", "consultado_en"},
					rows: [][]driver.Value{
						{valAdres, postID, "OFERTA_A", "adres", "ok", "OK", "SURA", `{"eps":"SURA"}`, tNueva},
						{valAdresVieja, postID, "OFERTA_A", "adres", "ok", "OK", "NUEVA EPS", `{"eps":"NUEVA EPS"}`, tVieja},
						{valRunt, postID, "CORREOHOJASDEVIDA", "runt", "ok", "INSCRITO_ACTIVO", "C2", `{"estado":"INSCRITO_ACTIVO"}`, tNueva},
					},
				}, nil
			}
			return consultaStub{}, nil
		},
		nil,
	)

	lista, err := a.ValidacionesVigentesDePersona(context.Background(), "1.037.000.111", "OFERTA_B")
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 2 {
		t.Fatalf("esperaba 2 fuentes únicas (adres, runt), got %d: %+v", len(lista), lista)
	}
	if lista[0].FuenteCodigo != "adres" || lista[0].DatosJSON != `{"eps":"SURA"}` || lista[0].OfertaOrigenID != "OFERTA_A" {
		t.Fatalf("debe conservar la validación más reciente de adres: %+v", lista[0])
	}
	if lista[1].FuenteCodigo != "runt" || lista[1].OfertaOrigenID != "CORREOHOJASDEVIDA" {
		t.Fatalf("validación runt inesperada: %+v", lista[1])
	}
}

func TestRegistrarReintentoTecnico(t *testing.T) {
	postID, _ := nuevoID()
	var ultimaQuery string
	var ultimosArgs []driver.NamedValue

	a, _ := nuevoAlmacenStub(t,
		func(q string, _ []driver.NamedValue) (consultaStub, error) {
			if strings.Contains(q, "SELECT reintentos_tecnicos FROM postulaciones") {
				return consultaStub{cols: []string{"reintentos_tecnicos"}, rows: [][]driver.Value{{int64(1)}}}, nil
			}
			return consultaStub{}, nil
		},
		func(q string, args []driver.NamedValue) (int64, int64, error) {
			ultimaQuery = q
			ultimosArgs = args
			return 0, 1, nil
		},
	)

	ahora := time.Date(2026, 11, 17, 15, 0, 0, 0, time.UTC)
	if err := a.RegistrarReintentoTecnico(context.Background(), idTexto(postID), modelos.TipoErrorTransitorio, "timeout simit", ahora); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ultimaQuery, "UPDATE postulaciones") || ultimosArgs[0].Value != "pendiente" || ultimosArgs[3].Value != int64(2) {
		t.Fatalf("actualización transitoria inesperada: q=%q args=%+v", ultimaQuery, ultimosArgs)
	}

	if err := a.RegistrarReintentoTecnico(context.Background(), idTexto(postID), modelos.TipoErrorDatosRevision, "APELLIDO_NO_COINCIDE", ahora); err != nil {
		t.Fatal(err)
	}
	if ultimosArgs[0].Value != modelos.EstadoIdentidadEnRevision || ultimosArgs[3].Value != int64(0) {
		t.Fatalf("error determinista debe pasar a identidad_en_revision sin reintentos: args=%+v", ultimosArgs)
	}
}

func TestConfirmarAusenciasYMarcarVigentes(t *testing.T) {
	ofertaID, _ := nuevoID()
	pVista, _ := nuevoID()
	pPrimeraAusencia, _ := nuevoID()
	pSegundaAusencia, _ := nuevoID()
	ejecuciones := []string{}

	a, _ := nuevoAlmacenStub(t,
		func(q string, _ []driver.NamedValue) (consultaStub, error) {
			switch {
			case strings.Contains(q, "FROM ofertas WHERE id_computrabajo"):
				return consultaStub{cols: []string{"id"}, rows: [][]driver.Value{{ofertaID}}}, nil
			case strings.Contains(q, "ausencias_consecutivas"):
				return consultaStub{
					cols: []string{"id", "url", "ausencias_consecutivas"},
					rows: [][]driver.Value{
						{pVista, "https://x/Detail/1", int64(1)},
						{pPrimeraAusencia, "https://x/Detail/2", int64(0)},
						{pSegundaAusencia, "https://x/Detail/3", int64(1)},
					},
				}, nil
			case strings.Contains(q, "FROM postulacion_fichas WHERE oferta_id"):
				return consultaStub{cols: []string{"postulacion_id", "clave_ficha_hash"}}, nil
			case strings.Contains(q, "FROM postulacion_fichas pf"):
				return consultaStub{cols: []string{"postulacion_id", "persona_id"}, rows: [][]driver.Value{{pVista, pVista}}}, nil
			default:
				return consultaStub{}, nil
			}
		},
		func(q string, _ []driver.NamedValue) (int64, int64, error) {
			ejecuciones = append(ejecuciones, q)
			return 0, 1, nil
		},
	)

	retiradas, err := a.ConfirmarAusenciasYMarcarVigentes(
		context.Background(),
		modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor"},
		[]string{"https://x/Detail/1"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(retiradas) != 1 || retiradas[0] != "https://x/Detail/3" {
		t.Fatalf("solo debía retirarse la de 2ª ausencia consecutiva, got %v", retiradas)
	}
	retiros := 0
	incrementos := 0
	reseteos := 0
	for _, q := range ejecuciones {
		if strings.Contains(q, "SET activa = 0, ausencias_consecutivas = ?") {
			retiros++
		} else if strings.Contains(q, "SET ausencias_consecutivas = ?") {
			incrementos++
		} else if strings.Contains(q, "SET ausencias_consecutivas = 0") {
			reseteos++
		}
	}
	if retiros != 1 || incrementos != 1 || reseteos != 1 {
		t.Fatalf("transiciones esperadas (retiros=1, inc=1, reset=1), got %d/%d/%d", retiros, incrementos, reseteos)
	}
}
