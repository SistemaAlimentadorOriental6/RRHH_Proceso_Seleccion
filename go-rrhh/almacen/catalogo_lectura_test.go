package almacen

import (
	"context"
	"database/sql/driver"
	"strings"
	"testing"
	"time"

	"go-rrhh/modelos"
)

func TestCatalogoVacantesYResumenGrupoKPIs(t *testing.T) {
	of1, _ := nuevoID()
	of2, _ := nuevoID()
	ahora := time.Date(2026, 11, 17, 14, 0, 0, 0, time.UTC)

	a, _ := nuevoAlmacenStub(t,
		func(q string, _ []driver.NamedValue) (consultaStub, error) {
			switch {
			case strings.Contains(q, "GROUP BY o.id, o.id_computrabajo"):
				return consultaStub{
					cols: []string{
						"id_computrabajo", "id_externo", "titulo", "slug", "origen", "url_candidatos",
						"cuenta_indice", "excluida", "activa_portal", "total_inscritos_portal", "estado_conteo", "error_conteo", "ultima_sincronizacion_en",
						"postulados", "personas_unicas", "aptos", "pendientes", "en_pausa", "semilleros", "no_aptos",
					},
					rows: [][]driver.Value{
						{"OF1", "OF1", "Conductor", "conductor", "computrabajo", "https://x/1", int64(0), false, true, int64(10), "ok", nil, ahora, int64(10), int64(10), int64(2), int64(2), int64(1), int64(3), int64(3)},
						{"OF2", "OF2", "Conductor", "conductor", "computrabajo", "https://x/2", int64(0), false, true, nil, "pendiente", nil, ahora, int64(5), int64(5), int64(1), int64(1), int64(0), int64(1), int64(2)},
					},
				}, nil
			case strings.Contains(q, "SELECT id, total_inscritos_portal FROM ofertas"):
				return consultaStub{
					cols: []string{"id", "total_inscritos_portal"},
					rows: [][]driver.Value{{of1, int64(10)}, {of2, nil}},
				}, nil
			case strings.Contains(q, "COUNT(DISTINCT po.persona_id)"):
				return consultaStub{
					cols: []string{"postulados", "personas_unicas", "aptos", "pendientes", "en_pausa", "semilleros", "no_aptos"},
					rows: [][]driver.Value{{int64(15), int64(12), int64(3), int64(3), int64(1), int64(4), int64(5)}},
				}, nil
			default:
				return consultaStub{}, nil
			}
		},
		nil,
	)

	vacantes, err := a.CatalogoVacantes(context.Background(), false, "todos")
	if err != nil {
		t.Fatal(err)
	}
	if len(vacantes) != 2 {
		t.Fatalf("esperaba 2 vacantes, got %d", len(vacantes))
	}
	if vacantes[0].Slug == vacantes[1].Slug {
		t.Fatalf("slugs repetidos debían desambiguarse: %q vs %q", vacantes[0].Slug, vacantes[1].Slug)
	}
	r0 := vacantes[0].Resumen
	if r0 == nil || r0.Postulados != r0.Aptos+r0.Semilleros+r0.Pendientes+r0.NoAptos {
		t.Fatalf("invariante KPI violada: %+v", r0)
	}

	grupo, err := a.ResumenGrupo(context.Background(), "grupo-operador-conductor", "Operador / Conductor", []string{"OF1", "OF2"})
	if err != nil {
		t.Fatal(err)
	}
	if grupo.Resumen.PersonasUnicas != 12 || grupo.Resumen.Postulados != 15 || grupo.TotalVacantes != 2 {
		t.Fatalf("resumen de grupo inesperado: %+v", grupo)
	}
	if grupo.TotalInscritosPortal == nil || *grupo.TotalInscritosPortal != 10 || grupo.ConteosCompletos {
		t.Fatalf("conteo parcial de grupo debe conservar suma conocida (10) con conteos_completos=false: %+v", grupo)
	}
}

func TestCandidatosDeAlcancePaginadosDeduplicacionYOrden(t *testing.T) {
	of1, _ := nuevoID()
	of2, _ := nuevoID()
	perA, _ := nuevoID()
	perB, _ := nuevoID()
	postA1, _ := nuevoID() // apto en OF1
	postA2, _ := nuevoID() // semillero en OF2 (misma persona)
	postB1, _ := nuevoID() // apto en OF2 con mayor score
	ahora := time.Date(2026, 11, 17, 14, 0, 0, 0, time.UTC)

	k, _ := nuevasClaves(claveA, claveB)
	cedA, _ := k.Cifrar("1037111222")
	cedB, _ := k.Cifrar("1037999888")

	a, _ := nuevoAlmacenStub(t,
		func(q string, _ []driver.NamedValue) (consultaStub, error) {
			switch {
			case strings.Contains(q, "SELECT id, total_inscritos_portal FROM ofertas"):
				return consultaStub{cols: []string{"id", "total_inscritos_portal"}, rows: [][]driver.Value{{of1, int64(2)}, {of2, int64(1)}}}, nil
			case strings.Contains(q, "COUNT(DISTINCT po.persona_id)"):
				return consultaStub{cols: []string{"postulados", "personas_unicas", "aptos", "pendientes", "en_pausa", "semilleros", "no_aptos"}, rows: [][]driver.Value{{int64(3), int64(2), int64(2), int64(0), int64(0), int64(1), int64(0)}}}, nil
			case strings.Contains(q, "COALESCE((SELECT ia.score_total"):
				return consultaStub{
					cols: []string{"id", "persona_id", "id_computrabajo", "titulo", "origen", "dictamen", "etapa_actual", "verificacion_pendiente", "clasificacion", "actualizado_en", "indice", "nombre", "cedula_cifrada", "score", "analizado_en"},
					rows: [][]driver.Value{
						{postA2, perA, "CORREOHOJASDEVIDA", "Correo", "correo", "no_apto", "completado", false, "semillero", ahora, int64(2), "Andrés Gómez", cedA, int64(70), ahora},
						{postA1, perA, "OF1", "Operador", "computrabajo", "apto", "completado", false, "reclutado_p1", ahora.Add(-time.Minute), int64(1), "Andrés Gómez", cedA, int64(82), ahora.Add(-time.Hour)},
						{postB1, perB, "OF2", "Conductor", "computrabajo", "apto", "completado", false, "reclutado_p1", ahora, int64(1), "Beatriz Ruiz", cedB, int64(94), nil},
					},
				}, nil
			case strings.Contains(q, "SELECT po.id, po.persona_id, po.dictamen"):
				return consultaStub{
					cols: []string{"id", "persona_id", "dictamen", "etapa_actual", "error_proceso", "tipo_error_proceso", "reintentos_tecnicos", "proximo_reintento_en", "cedula_cifrada", "id_computrabajo", "titulo", "origen", "nacimiento", "indice", "nombre", "edad", "slug_persona", "genero", "url_detalle", "url_cv", "url_foto", "ev_id", "es_apto", "ev_gen", "c_gen", "c_eps", "c_runt", "c_simit", "d_eps", "d_runt", "d_simit", "desc", "verif", "rver", "clasif", "sem", "omision"},
					rows: [][]driver.Value{
						{postA1, perA, "apto", "completado", nil, nil, int64(0), nil, cedA, "OF1", "Operador", "computrabajo", nil, int64(1), int64(31), "Andrés Gómez", "andres-gomez", "Hombre", "https://x/1", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "reclutado_p1", nil, nil},
						{postB1, perB, "apto", "completado", nil, nil, int64(0), nil, cedB, "OF2", "Conductor", "computrabajo", nil, int64(1), int64(34), "Beatriz Ruiz", "beatriz-ruiz", "Mujer", "https://x/2", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "reclutado_p1", nil, nil},
					},
				}, nil
			default:
				return consultaStub{}, nil
			}
		},
		nil,
	)

	// 1. Deduplicación + orden mayor_score.
	pag, err := a.CandidatosDeAlcancePaginados(
		context.Background(),
		[]string{"OF1", "CORREOHOJASDEVIDA"},
		modelos.AlcanceCatalogo{Tipo: "grupo", ID: "grupo-operador-conductor", Titulo: "Operador / Conductor"},
		modelos.ConsultaCandidatos{DeduplicarPersona: true, Orden: "mayor_score", Limite: 10},
	)
	if err != nil {
		t.Fatal(err)
	}
	if pag.Paginacion.Total != 2 || len(pag.Items) != 2 {
		t.Fatalf("debía deduplicar 3 postulaciones en 2 personas: %+v", pag)
	}
	if pag.Items[0].Nombre != "Beatriz Ruiz" || pag.Items[1].Nombre != "Andrés Gómez" {
		t.Fatalf("orden mayor_score incorrecto: %s, %s", pag.Items[0].Nombre, pag.Items[1].Nombre)
	}
	if pag.Items[1].PostulacionID != idTexto(postA1) || len(pag.Items[1].PostulacionesRelacionadas) != 2 {
		t.Fatalf("debía elegir la postulación apta (%s) y adjuntar 2 relacionadas: %+v", idTexto(postA1), pag.Items[1].PostulacionesRelacionadas)
	}

	recientes, err := a.CandidatosDeAlcancePaginados(context.Background(), []string{"OF1", "CORREOHOJASDEVIDA"},
		pag.Alcance, modelos.ConsultaCandidatos{DeduplicarPersona: true, Orden: "ultimo_analisis", Limite: 1})
	if err != nil || len(recientes.Items) != 1 || recientes.Items[0].PostulacionID != idTexto(postA1) ||
		recientes.Items[0].AnalizadoEn == nil || !recientes.Items[0].AnalizadoEn.Equal(ahora) {
		t.Fatalf("primera página por último análisis de la persona: %+v, %v", recientes, err)
	}

	// Búsqueda por cédula cifrada.
	pagCed, err := a.CandidatosDeAlcancePaginados(
		context.Background(),
		[]string{"OF1", "CORREOHOJASDEVIDA"},
		modelos.AlcanceCatalogo{Tipo: "grupo", ID: "grupo-operador-conductor", Titulo: "Operador / Conductor"},
		modelos.ConsultaCandidatos{DeduplicarPersona: true, Busqueda: "1037111222", Limite: 10},
	)
	if err != nil || pagCed.Paginacion.Total != 1 || pagCed.Items[0].Cedula != "1037111222" {
		t.Fatalf("búsqueda por cédula cifrada falló: err=%v pag=%+v", err, pagCed)
	}
}

func TestTrabajosAnalisisIdempotenciaYConflicto(t *testing.T) {
	ofA, _ := nuevoID()
	ofB, _ := nuevoID()
	jobA, _ := nuevoID()
	ahora := time.Date(2026, 11, 17, 14, 0, 0, 0, time.UTC)

	filaTrabajo := func(id, oferta []byte, ofertaCT, estado string) []driver.Value {
		return []driver.Value{
			id, tipoAnalisisVacante, oferta, ofertaCT, "Operador",
			estado, false, int64(1), "{}", "idem-1", "", "", "", "rrhh@sao6",
			ahora, ahora, ahora, nil, int64(3),
		}
	}

	// Caso 1: ya existe job en curso de la MISMA oferta -> idempotente (creado=false, conflicto=nil).
	a1, _ := nuevoAlmacenStub(t,
		func(q string, _ []driver.NamedValue) (consultaStub, error) {
			switch {
			case strings.Contains(q, "FROM ofertas WHERE id_computrabajo"):
				return consultaStub{cols: []string{"id"}, rows: [][]driver.Value{{ofA}}}, nil
			case strings.Contains(q, "t.clave_idempotencia = ?"):
				return consultaStub{}, nil
			case strings.Contains(q, "t.estado IN ('pendiente', 'en_curso')"):
				return consultaStub{
					cols: []string{"id", "tipo", "oferta_id", "id_ct", "titulo", "estado", "cancelar", "intentos", "opciones", "clave", "resumen", "prog", "error", "sol", "creado", "iniciado", "act", "term", "ev"},
					rows: [][]driver.Value{filaTrabajo(jobA, ofA, "OF_A", "en_curso")},
				}, nil
			default:
				return consultaStub{}, nil
			}
		},
		nil,
	)
	trab, creado, conflicto, err := a1.CrearORecuperarTrabajoAnalisis(context.Background(), modelos.OfertaLaboral{ID: "OF_A", Titulo: "Operador"}, "{}", "idem-1", "rrhh@sao6")
	if err != nil || creado || conflicto != nil || trab.ID != idTexto(jobA) {
		t.Fatalf("idempotencia misma oferta falló: trab=%+v creado=%v conflicto=%v err=%v", trab, creado, conflicto, err)
	}

	// Caso 2: existe job en curso de OTRA oferta -> conflicto != nil.
	a2, _ := nuevoAlmacenStub(t,
		func(q string, _ []driver.NamedValue) (consultaStub, error) {
			switch {
			case strings.Contains(q, "FROM ofertas WHERE id_computrabajo"):
				return consultaStub{cols: []string{"id"}, rows: [][]driver.Value{{ofB}}}, nil
			case strings.Contains(q, "t.estado IN ('pendiente', 'en_curso')"):
				return consultaStub{
					cols: []string{"id", "tipo", "oferta_id", "id_ct", "titulo", "estado", "cancelar", "intentos", "opciones", "clave", "resumen", "prog", "error", "sol", "creado", "iniciado", "act", "term", "ev"},
					rows: [][]driver.Value{filaTrabajo(jobA, ofA, "OF_A", "en_curso")},
				}, nil
			default:
				return consultaStub{}, nil
			}
		},
		nil,
	)
	_, creado, conflicto, err = a2.CrearORecuperarTrabajoAnalisis(context.Background(), modelos.OfertaLaboral{ID: "OF_B", Titulo: "Conductor"}, "{}", "", "rrhh@sao6")
	if err != nil || creado || conflicto == nil || conflicto.OfertaID != "OF_A" {
		t.Fatalf("conflicto con otra oferta falló: creado=%v conflicto=%+v err=%v", creado, conflicto, err)
	}
}

func TestColumnasNecesariasIncluyeMigracion026(t *testing.T) {
	if versionEsquema != 26 {
		t.Fatalf("versionEsquema esperada = 26, got %d", versionEsquema)
	}
	requeridas := []string{
		"ofertas.total_inscritos_portal",
		"trabajos.clave_idempotencia",
		"postulaciones.proximo_reintento_en",
		"validaciones.origen_reuso_id",
	}
	presentes := map[string]bool{}
	for _, c := range columnasNecesarias {
		presentes[c] = true
	}
	for _, r := range requeridas {
		if !presentes[r] {
			t.Errorf("falta columna obligatoria %s en columnasNecesarias", r)
		}
	}
}

func TestSincronizarCatalogoYTransversalYPostulacionPorID(t *testing.T) {
	of1, _ := nuevoID()
	perA, _ := nuevoID()
	postA, _ := nuevoID()
	ahora := time.Date(2026, 11, 17, 15, 0, 0, 0, time.UTC)
	k, _ := nuevasClaves(claveA, claveB)
	cedA, _ := k.Cifrar("1037555666")
	var marcoInactivas bool

	a, _ := nuevoAlmacenStub(t,
		func(q string, _ []driver.NamedValue) (consultaStub, error) {
			switch {
			case strings.Contains(q, "SELECT id FROM ofertas WHERE id_computrabajo"):
				return consultaStub{}, nil
			case strings.Contains(q, "COUNT(DISTINCT po.persona_id)"):
				return consultaStub{cols: []string{"p", "pu", "a", "pe", "ep", "s", "na"}, rows: [][]driver.Value{{int64(1), int64(1), int64(0), int64(0), int64(0), int64(1), int64(0)}}}, nil
			case strings.Contains(q, "COALESCE((SELECT ia.score_total"):
				return consultaStub{
					cols: []string{"id", "persona_id", "id_ct", "titulo", "origen", "dictamen", "etapa", "vp", "clasif", "act", "ind", "nom", "ced", "sc", "analizado_en"},
					rows: [][]driver.Value{{postA, perA, "OF1", "Operador", "computrabajo", "no_apto", "completado", false, "semillero", ahora, int64(1), "Mateo Diaz", cedA, int64(65), ahora}},
				}, nil
			case strings.Contains(q, "SELECT po.id, po.persona_id, po.dictamen"):
				return consultaStub{
					cols: []string{"id", "persona_id", "dictamen", "etapa_actual", "error_proceso", "tipo_error_proceso", "reintentos_tecnicos", "proximo_reintento_en", "cedula_cifrada", "id_computrabajo", "titulo", "origen", "nacimiento", "indice", "edad", "nombre", "slug_persona", "genero", "url_detalle", "url_cv", "url_foto", "ev_id", "es_apto", "ev_gen", "c_gen", "c_eps", "c_runt", "c_simit", "d_eps", "d_runt", "d_simit", "desc", "verif", "rver", "clasif", "sem", "omision"},
					rows: [][]driver.Value{{postA, perA, "no_apto", "completado", nil, nil, int64(0), nil, cedA, "OF1", "Operador", "computrabajo", nil, int64(1), int64(25), "Mateo Diaz", "mateo-diaz", "Hombre", "https://x/1", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "semillero", nil, nil}},
				}, nil
			case strings.Contains(q, "FROM postulaciones po") && strings.Contains(q, "WHERE po.persona_id = ?"):
				return consultaStub{
					cols: []string{"id", "id_ct", "titulo", "origen", "clasif", "etapa"},
					rows: [][]driver.Value{{postA, "OF1", "Operador", "computrabajo", "semillero", "completado"}},
				}, nil
			default:
				return consultaStub{}, nil
			}
		},
		func(q string, _ []driver.NamedValue) (int64, int64, error) {
			if strings.Contains(q, "UPDATE ofertas SET activa_portal = 0") {
				marcoInactivas = true
			}
			return 0, 1, nil
		},
	)
	_ = of1

	tot := 40
	err := a.SincronizarCatalogoOfertas(context.Background(), []modelos.VacanteCatalogo{
		{ID: strings.Repeat("X", 40), Titulo: "Operador Largo", Origen: "computrabajo", TotalInscritosPortal: &tot},
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	if !marcoInactivas {
		t.Error("SincronizarCatalogoOfertas con marcarAusentesInactivas=true debió desactivar ausentes")
	}

	trans, err := a.CandidatosTransversalesPaginados(context.Background(), modelos.ConsultaCandidatos{Filtro: "semilleros", Limite: 10})
	if err != nil || trans.Paginacion.Total != 1 || trans.Items[0].Nombre != "Mateo Diaz" {
		t.Fatalf("CandidatosTransversalesPaginados falló: err=%v trans=%+v", err, trans)
	}

	cand, err := a.PostulacionPorIdentificador(context.Background(), "post:"+idTexto(postA), false)
	if err != nil || cand.PostulacionID != idTexto(postA) {
		t.Fatalf("PostulacionPorIdentificador falló: err=%v cand=%+v", err, cand)
	}
}

func TestRankingIADesdeBase(t *testing.T) {
	postID, _ := nuevoID()
	perID, _ := nuevoID()
	ahora := time.Date(2026, 11, 17, 15, 0, 0, 0, time.UTC)
	k, _ := nuevasClaves(claveA, claveB)
	ced, _ := k.Cifrar("1037000111")

	a, _ := nuevoAlmacenStub(t,
		func(q string, _ []driver.NamedValue) (consultaStub, error) {
			switch {
			case strings.Contains(q, "SELECT 1 FROM evaluaciones_ia"):
				return consultaStub{cols: []string{"1"}, rows: [][]driver.Value{{int64(1)}}}, nil
			case strings.Contains(q, "SELECT po.id, ia.sintesis, ia.evaluado_en"):
				return consultaStub{
					cols: []string{"id", "sintesis", "evaluado_en"},
					rows: [][]driver.Value{{postID, `{"score_total":92,"dictamen":"Apto Prioritario"}`, ahora}},
				}, nil
			case strings.Contains(q, "SELECT po.id, po.persona_id, po.dictamen"):
				return consultaStub{
					cols: []string{"id", "persona_id", "dictamen", "etapa_actual", "error_proceso", "tipo_error_proceso", "reintentos_tecnicos", "proximo_reintento_en", "cedula_cifrada", "id_computrabajo", "titulo", "origen", "nacimiento", "indice", "edad", "nombre", "slug_persona", "genero", "url_detalle", "url_cv", "url_foto", "ev_id", "es_apto", "ev_gen", "c_gen", "c_eps", "c_runt", "c_simit", "d_eps", "d_runt", "d_simit", "desc", "verif", "rver", "clasif", "sem", "omision"},
					rows: [][]driver.Value{{postID, perID, "apto", "completado", nil, nil, int64(0), nil, ced, "OF1", "Operador", "computrabajo", nil, int64(1), int64(30), "Carlos Perez", "carlos-perez", "Hombre", "https://x/1", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "reclutado_p1", nil, nil}},
				}, nil
			default:
				return consultaStub{}, nil
			}
		},
		nil,
	)

	tiene, err := a.TieneRankingIAEnBase(context.Background())
	if err != nil || !tiene {
		t.Fatalf("TieneRankingIAEnBase = %v, %v", tiene, err)
	}
	ranking, err := a.RankingIADesdeBase(context.Background(), "")
	if err != nil || len(ranking) != 1 || ranking[0].Puesto != 1 || ranking[0].EvaluacionIA.ScoreTotal != 92 {
		t.Fatalf("RankingIADesdeBase falló: err=%v ranking=%+v", err, ranking)
	}
}
