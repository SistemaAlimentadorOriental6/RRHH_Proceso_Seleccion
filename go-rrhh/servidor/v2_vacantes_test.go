package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-rrhh/configuracion"
	"go-rrhh/modelos"
)

type catalogoVacantesFalsoV2 struct {
	vacantes       []modelos.VacanteCatalogo
	kpisGrupo      modelos.ResumenKpis
	personasUnicas int
	errCatalogo    error
	errResumen     error
}

func (f *catalogoVacantesFalsoV2) CatalogoVacantes(_ context.Context, incluirExcluidas bool, origen string) ([]modelos.VacanteCatalogo, error) {
	if f.errCatalogo != nil {
		return nil, f.errCatalogo
	}
	var res []modelos.VacanteCatalogo
	for _, v := range f.vacantes {
		if !incluirExcluidas && v.Excluida {
			continue
		}
		if origen != "" && origen != "todos" && v.Origen != origen {
			continue
		}
		res = append(res, v)
	}
	return res, nil
}

func (f *catalogoVacantesFalsoV2) ResumenGrupo(_ context.Context, slugGrupo, tituloGrupo string, idsMiembros []string) (modelos.GrupoVacantesCatalogo, error) {
	if f.errResumen != nil {
		return modelos.GrupoVacantesCatalogo{}, f.errResumen
	}
	resumen := f.kpisGrupo
	if resumen.PersonasUnicas == 0 {
		resumen.PersonasUnicas = f.personasUnicas
	}
	return modelos.GrupoVacantesCatalogo{
		Slug:          slugGrupo,
		Titulo:        tituloGrupo,
		IDsMiembros:   idsMiembros,
		TotalVacantes: len(idsMiembros),
		Resumen:       resumen,
	}, nil
}

func TestCatalogoVacantesV2SinCredencialesYConGrupo(t *testing.T) {
	cfg := &configuracion.Configuracion{
		DirectorioDescargas: t.TempDir(),
	}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "test")
	defer ctrl.Detener()

	falso := &catalogoVacantesFalsoV2{
		vacantes: []modelos.VacanteCatalogo{
			{
				ID:           "vac-op-1",
				IDClave:      "vac-op-1",
				Slug:         "operador-bus-urbano",
				Titulo:       "Operador de bus urbano",
				Origen:       "computrabajo",
				ActivaPortal: true,
				Procesada:    true,
				EstadoConteo: "ok",
				Resumen: &modelos.ResumenKpis{
					Postulados:   12,
					ReclutadosP1: 6,
					Aptos:        3,
					Semilleros:   2,
					Pendientes:   1,
					NoAptos:      3,
				},
			},
			{
				ID:           "correo",
				IDClave:      "correo",
				Slug:         "buzon-correo",
				Titulo:       "Buzón de correo",
				Origen:       "correo",
				ActivaPortal: true,
				Procesada:    true,
				EstadoConteo: "ok",
				Resumen: &modelos.ResumenKpis{
					Postulados:   8,
					ReclutadosP1: 4,
					Aptos:        2,
					Semilleros:   1,
					Pendientes:   1,
					NoAptos:      2,
				},
			},
			{
				ID:           "vac-aux-1",
				IDClave:      "vac-aux-1",
				Slug:         "auxiliar-administrativo",
				Titulo:       "Auxiliar administrativo",
				Origen:       "computrabajo",
				ActivaPortal: true,
				Excluida:     true,
			},
		},
		kpisGrupo: modelos.ResumenKpis{
			Postulados:     18,
			PersonasUnicas: 18,
			ReclutadosP1:   9,
			Aptos:          5,
			Semilleros:     3,
			Pendientes:     1,
			NoAptos:        4,
		},
		personasUnicas: 18,
	}
	ctrl.ConfigurarAdaptadoresV2(falso)

	// Ocupamos semComputrabajo para demostrar que GET /api/v2/vacantes jamás bloquea en el navegador.
	ctrl.semComputrabajo <- struct{}{}
	defer func() { <-ctrl.semComputrabajo }()

	srv := &ServidorWeb{controlador: ctrl}
	h := srv.rutas()

	req := httptest.NewRequest(http.MethodGet, "/api/v2/vacantes", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v2/vacantes código = %d; quería 200 (%s)", rec.Code, rec.Body.String())
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("se esperaba cabecera ETag en /api/v2/vacantes")
	}

	var resp modelos.CatalogoVacantesRespuesta
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if len(resp.Vacantes) != 2 {
		t.Fatalf("vacantes devueltas = %d; quería 2", len(resp.Vacantes))
	}
	if len(resp.Grupos) != 1 {
		t.Fatalf("grupos devueltos = %d; quería 1", len(resp.Grupos))
	}
	grupo := resp.Grupos[0]
	if grupo.Slug != SlugGrupoOperadorConductor {
		t.Errorf("slug del grupo = %q; quería %q", grupo.Slug, SlugGrupoOperadorConductor)
	}
	if grupo.Resumen.PersonasUnicas != 18 || grupo.Resumen.Semilleros != 3 {
		t.Errorf("métricas del grupo incorrectas: %+v", grupo)
	}

	// Revalidación condicional con ETag -> 304 Not Modified.
	req304 := httptest.NewRequest(http.MethodGet, "/api/v2/vacantes", nil)
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Errorf("con If-None-Match código = %d; quería 304", rec304.Code)
	}
}

func TestCatalogoVacantesV2PropagaErroresBaseDatos(t *testing.T) {
	cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "test")
	defer ctrl.Detener()

	srv := &ServidorWeb{controlador: ctrl}
	h := srv.rutas()

	// 1. Sin base de datos configurada -> 503 Service Unavailable.
	reqSinDB := httptest.NewRequest(http.MethodGet, "/api/v2/vacantes", nil)
	recSinDB := httptest.NewRecorder()
	h.ServeHTTP(recSinDB, reqSinDB)
	if recSinDB.Code != http.StatusServiceUnavailable {
		t.Fatalf("sin DB código = %d; quería 503 (%s)", recSinDB.Code, recSinDB.Body.String())
	}

	// 2. Con fallo en la consulta MySQL -> nunca devuelve 200 con KPIs en 0.
	ctrl.ConfigurarAdaptadoresV2(&catalogoVacantesFalsoV2{
		errCatalogo: errors.New("conexión MySQL interrumpida"),
	})
	reqErr := httptest.NewRequest(http.MethodGet, "/api/v2/vacantes", nil)
	recErr := httptest.NewRecorder()
	h.ServeHTTP(recErr, reqErr)
	if recErr.Code != http.StatusInternalServerError && recErr.Code != http.StatusServiceUnavailable {
		t.Fatalf("con fallo MySQL código = %d; quería 500 o 503 (%s)", recErr.Code, recErr.Body.String())
	}
	var cuerpoErr CuerpoErrorV2
	if err := json.Unmarshal(recErr.Body.Bytes(), &cuerpoErr); err != nil || cuerpoErr.Error.Codigo == "" {
		t.Fatalf("formato de error v2 inválido: %s", recErr.Body.String())
	}
}

func TestResumenGrupoV2YKpis(t *testing.T) {
	cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "test")
	defer ctrl.Detener()

	ctrl.ConfigurarAdaptadoresV2(&catalogoVacantesFalsoV2{
		vacantes: []modelos.VacanteCatalogo{
			{ID: "op-1", IDClave: "op-1", Titulo: "Conductor de vehículo", Origen: "computrabajo", ActivaPortal: true},
			{ID: "correo", IDClave: "correo", Titulo: "Buzón de correo", Origen: "correo", ActivaPortal: true},
		},
		kpisGrupo: modelos.ResumenKpis{
			Postulados:     10,
			PersonasUnicas: 10,
			ReclutadosP1:   5,
			Aptos:          3,
			Semilleros:     2,
			Pendientes:     1,
			NoAptos:        1,
		},
		personasUnicas: 10,
	})

	srv := &ServidorWeb{controlador: ctrl}
	h := srv.rutas()

	for _, ruta := range []string{
		"/api/v2/grupos/grupo-operador-conductor/resumen",
		"/api/v2/grupos/grupo-operador-conductor/kpis",
	} {
		req := httptest.NewRequest(http.MethodGet, ruta, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s código = %d; quería 200 (%s)", ruta, rec.Code, rec.Body.String())
		}
		var res RespuestaResumenGrupoV2
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("JSON inválido en %s: %v", ruta, err)
		}
		if res.Grupo.Resumen.PersonasUnicas != 10 || res.Grupo.Resumen.Semilleros != 2 || len(res.Grupo.IDsMiembros) != 2 {
			t.Errorf("respuesta inesperada en %s: %+v", ruta, res)
		}
	}

	req404 := httptest.NewRequest(http.MethodGet, "/api/v2/grupos/grupo-inexistente/resumen", nil)
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Errorf("grupo inexistente código = %d; quería 404", rec404.Code)
	}
}
