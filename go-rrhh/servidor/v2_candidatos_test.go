package servidor

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-rrhh/almacen"
	"go-rrhh/configuracion"
	"go-rrhh/modelos"
)

type lectorCandidatosFalsoV2 struct {
	catalogoVacantesFalsoV2
	ultimosIDsOfertas []string
	ultimoAlcance     modelos.AlcanceCatalogo
	ultimaConsulta    modelos.ConsultaCandidatos
	pagina            modelos.PaginaCandidatosRespuesta
	porIdentificador  map[string]modelos.Candidato
	ultimoIncluirCV   bool
}

func (f *lectorCandidatosFalsoV2) CandidatosDeAlcancePaginados(
	_ context.Context,
	idsOfertas []string,
	alcance modelos.AlcanceCatalogo,
	consulta modelos.ConsultaCandidatos,
) (modelos.PaginaCandidatosRespuesta, error) {
	f.ultimosIDsOfertas = append([]string(nil), idsOfertas...)
	f.ultimoAlcance = alcance
	f.ultimaConsulta = consulta
	res := f.pagina
	res.Alcance = alcance
	res.Paginacion = modelos.PaginacionRespuesta{
		Total:  len(res.Items),
		Limite: consulta.Limite,
		Offset: consulta.Offset,
		HayMas: false,
	}
	return res, nil
}

func (f *lectorCandidatosFalsoV2) CandidatosTransversalesPaginados(
	_ context.Context,
	consulta modelos.ConsultaCandidatos,
) (modelos.PaginaCandidatosRespuesta, error) {
	f.ultimaConsulta = consulta
	res := f.pagina
	res.Alcance = modelos.AlcanceCatalogo{
		Tipo:   "transversal",
		ID:     "todos",
		Titulo: "Todas las vacantes",
	}
	res.Paginacion = modelos.PaginacionRespuesta{
		Total:  len(res.Items),
		Limite: consulta.Limite,
		Offset: consulta.Offset,
	}
	return res, nil
}

func (f *lectorCandidatosFalsoV2) PostulacionPorIdentificador(
	_ context.Context,
	identificador string,
	incluirCV bool,
) (*modelos.Candidato, error) {
	f.ultimoIncluirCV = incluirCV
	if c, ok := f.porIdentificador[identificador]; ok {
		copia := c
		if !incluirCV {
			copia.TextoPerfil = ""
		}
		return &copia, nil
	}
	return nil, sql.ErrNoRows
}

func TestCandidatosV2PorGrupoVacanteTransversalYPostulacionSinSemCT(t *testing.T) {
	cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "test")
	defer ctrl.Detener()

	falso := &lectorCandidatosFalsoV2{
		catalogoVacantesFalsoV2: catalogoVacantesFalsoV2{
			vacantes: []modelos.VacanteCatalogo{
				{
					ID:           "ABCDEF123456",
					IDClave:      "ABCDEF123456",
					Slug:         "operador-alimentador",
					Titulo:       "Operador alimentador",
					Origen:       "computrabajo",
					ActivaPortal: true,
				},
				{
					ID:           "correo",
					IDClave:      "correo",
					Slug:         "buzon-correo",
					Titulo:       "Buzón de correo",
					Origen:       "correo",
					ActivaPortal: true,
				},
			},
		},
		pagina: modelos.PaginaCandidatosRespuesta{
			KPIs: modelos.ResumenKpis{Postulados: 2, ReclutadosP1: 1, Semilleros: 1},
			Items: []modelos.Candidato{
				{
					IdentidadEstable:   "id-1",
					PostulacionID:      "post-1",
					Nombre:             "Juan Pérez",
					Cedula:             "1010",
					SlugUnico:          "juan_perez_1010",
					OrigenValidaciones: "reutilizadas",
					PostulacionesRelacionadas: []modelos.PostulacionRelacionada{
						{PostulacionID: "post-0", OfertaID: "correo", OfertaTitulo: "Buzón de correo"},
					},
				},
			},
		},
		porIdentificador: map[string]modelos.Candidato{
			"post-1": {
				IdentidadEstable: "id-1",
				PostulacionID:    "post-1",
				Nombre:           "Juan Pérez",
				SlugUnico:        "juan_perez_1010",
				TextoPerfil:      "Experiencia 5 años conducción servicio público",
			},
		},
	}
	ctrl.ConfigurarAdaptadoresV2(falso)
	ctrl.repositorio = NuevoRepositorioMySQL(NuevoRepositorioDisco(cfg.DirectorioDescargas), &lectorFalso{
		ofertas: []almacen.OfertaProcesada{{IDComputrabajo: "ABCDEF123456", Slug: "operador-alimentador", Titulo: "Operador alimentador"}},
		candidatos: map[string][]modelos.Candidato{
			"ABCDEF123456": {{Nombre: "Juan Pérez", Cedula: "1010"}},
		},
	}, cfg.DirectorioDescargas)

	// Bloqueamos semComputrabajo: ninguna consulta de candidatos v2 ni v1 debe esperar al navegador.
	ctrl.semComputrabajo <- struct{}{}
	defer func() { <-ctrl.semComputrabajo }()

	srv := &ServidorWeb{controlador: ctrl}
	h := srv.rutas()

	// 1. Por grupo: deduplicar_persona=true por defecto, soporta orden=mayor_score y emite X-Total-Count.
	reqGrupo := httptest.NewRequest(http.MethodGet, "/api/v2/grupos/grupo-operador-conductor/candidatos?filtro=semilleros&orden=mayor_score&limite=25&offset=0", nil)
	recGrupo := httptest.NewRecorder()
	h.ServeHTTP(recGrupo, reqGrupo)
	if recGrupo.Code != http.StatusOK {
		t.Fatalf("GET candidatos grupo código = %d; quería 200 (%s)", recGrupo.Code, recGrupo.Body.String())
	}
	if recGrupo.Header().Get("X-Total-Count") != "1" {
		t.Errorf("X-Total-Count = %q; quería 1", recGrupo.Header().Get("X-Total-Count"))
	}
	if !falso.ultimaConsulta.DeduplicarPersona || falso.ultimaConsulta.Orden != "mayor_score" || falso.ultimaConsulta.Filtro != "semilleros" {
		t.Errorf("consulta recibida en grupo inesperada: %+v", falso.ultimaConsulta)
	}

	// 2. Por vacante (slug): deduplicar_persona=false por defecto.
	reqVac := httptest.NewRequest(http.MethodGet, "/api/v2/vacantes/operador-alimentador/candidatos?orden=menor_score", nil)
	recVac := httptest.NewRecorder()
	h.ServeHTTP(recVac, reqVac)
	if recVac.Code != http.StatusOK {
		t.Fatalf("GET candidatos vacante código = %d; quería 200 (%s)", recVac.Code, recVac.Body.String())
	}
	if falso.ultimaConsulta.DeduplicarPersona || falso.ultimaConsulta.Orden != "menor_score" {
		t.Errorf("consulta recibida en vacante inesperada: %+v", falso.ultimaConsulta)
	}
	if len(falso.ultimosIDsOfertas) != 1 || falso.ultimosIDsOfertas[0] != "ABCDEF123456" {
		t.Errorf("idsOfertas resueltos = %v; quería [ABCDEF123456]", falso.ultimosIDsOfertas)
	}

	// 3. Transversal (/api/v2/candidatos): soporta deduplicar_persona=true, filtro y búsqueda.
	reqTrans := httptest.NewRequest(http.MethodGet, "/api/v2/candidatos?filtro=no_aptos&deduplicar_persona=true&busqueda=Juan&orden=nombre", nil)
	recTrans := httptest.NewRecorder()
	h.ServeHTTP(recTrans, reqTrans)
	if recTrans.Code != http.StatusOK {
		t.Fatalf("GET /api/v2/candidatos código = %d; quería 200 (%s)", recTrans.Code, recTrans.Body.String())
	}
	if !falso.ultimaConsulta.DeduplicarPersona || falso.ultimaConsulta.Filtro != "no_aptos" || falso.ultimaConsulta.Busqueda != "Juan" {
		t.Errorf("consulta transversal inesperada: %+v", falso.ultimaConsulta)
	}

	// 4. Recarga puntual de postulación con y sin texto_cv.
	reqPostSinCV := httptest.NewRequest(http.MethodGet, "/api/v2/postulaciones/post-1", nil)
	recPostSinCV := httptest.NewRecorder()
	h.ServeHTTP(recPostSinCV, reqPostSinCV)
	if recPostSinCV.Code != http.StatusOK {
		t.Fatalf("GET /api/v2/postulaciones/post-1 código = %d; quería 200", recPostSinCV.Code)
	}
	var candSinCV modelos.Candidato
	_ = json.Unmarshal(recPostSinCV.Body.Bytes(), &candSinCV)
	if candSinCV.TextoPerfil != "" {
		t.Errorf("sin incluir_cv no debe devolver texto_cv: %q", candSinCV.TextoPerfil)
	}

	reqPostConCV := httptest.NewRequest(http.MethodGet, "/api/v2/postulaciones/post-1?incluir_cv=1", nil)
	recPostConCV := httptest.NewRecorder()
	h.ServeHTTP(recPostConCV, reqPostConCV)
	var candConCV modelos.Candidato
	_ = json.Unmarshal(recPostConCV.Body.Bytes(), &candConCV)
	if candConCV.TextoPerfil == "" {
		t.Error("con incluir_cv=1 se esperaba texto_cv poblado")
	}

	// 5. No encontrada -> 404 uniforme.
	req404 := httptest.NewRequest(http.MethodGet, "/api/v2/postulaciones/inexistente", nil)
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Errorf("postulación inexistente código = %d; quería 404", rec404.Code)
	}

	// 6. Compatibilidad v1: GET /api/computrabajo/vacantes/{id}/candidatos tampoco bloquea en semCT.
	reqV1 := httptest.NewRequest(http.MethodGet, "/api/computrabajo/vacantes/ABCDEF123456/candidatos", nil)
	recV1 := httptest.NewRecorder()
	h.ServeHTTP(recV1, reqV1)
	if recV1.Code != http.StatusOK {
		t.Errorf("v1 candidatos guardados bloqueó o falló: código = %d (%s)", recV1.Code, recV1.Body.String())
	}
}

type baseConRankingFalsa struct {
	lectorFalso
	tieneRanking bool
	ranking      []modelos.CandidatoCalificadoIA
}

func (b *baseConRankingFalsa) TieneRankingIAEnBase(_ context.Context) (bool, error) {
	return b.tieneRanking, nil
}

func (b *baseConRankingFalsa) RankingIADesdeBase(_ context.Context, _ string) ([]modelos.CandidatoCalificadoIA, error) {
	return b.ranking, nil
}

func TestRepositorioMySQLLeeRankingIADesdeBaseSinCacheCiego(t *testing.T) {
	dir := t.TempDir()
	disco := NuevoRepositorioDisco(dir)
	base := &baseConRankingFalsa{
		lectorFalso: lectorFalso{
			ofertas:    []almacen.OfertaProcesada{{IDComputrabajo: "of-1", Slug: "operador", Titulo: "Operador"}},
			candidatos: map[string][]modelos.Candidato{"of-1": {{Nombre: "Ana", Cedula: "123"}}},
		},
		tieneRanking: true,
		ranking: []modelos.CandidatoCalificadoIA{
			{
				Puesto:       1,
				Candidato:    modelos.RegistroApto{Nombre: "Ana", Cedula: "123"},
				EvaluacionIA: modelos.EvaluacionIA{ScoreTotal: 92},
			},
		},
	}
	repo := NuevoRepositorioMySQL(disco, base, dir)

	tiene, err := repo.TieneRankingIA()
	if err != nil || !tiene {
		t.Fatalf("TieneRankingIA() = %v, %v; quería true, nil", tiene, err)
	}
	lista, err := repo.ObtenerRankingOferta("operador")
	if err != nil || len(lista) != 1 || lista[0].EvaluacionIA.ScoreTotal != 92 {
		t.Fatalf("ObtenerRankingOferta() = %+v, %v; quería 1 candidato con puntaje 92", lista, err)
	}

	// Verificar que cambios en la base se reflejan inmediatamente sin esperar 3s de caché.
	base.ofertas = append(base.ofertas, almacen.OfertaProcesada{IDComputrabajo: "of-2", Slug: "conductor", Titulo: "Conductor"})
	ofertas, err := repo.ListarOfertas()
	if err != nil || len(ofertas) != 2 {
		t.Fatalf("ListarOfertas() tras cambio inmediato = %d (%v); quería 2 sin caché ciego", len(ofertas), err)
	}
}
