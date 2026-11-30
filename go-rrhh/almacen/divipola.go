package almacen

import (
	"context"
	"strings"
)

// FilaDivipola es una fila del conjunto de municipios de datos.gov.co (82di-kkh9).
type FilaDivipola struct {
	CodMpio string `json:"cod_mpio"`
	Dpto    string `json:"dpto"`
	NomMpio string `json:"nom_mpio"`
}

// CargarDivipola guarda o actualiza departamentos y municipios. Las filas incompletas se ignoran. Es seguro repetirlo.
// Devuelve cuántos departamentos y municipios quedaron cargados.
func (a *Almacen) CargarDivipola(ctx context.Context, filas []FilaDivipola) (int, int, error) {
	departamentos := map[string]string{}
	type municipio struct{ codigo, departamento, nombre string }
	var municipios []municipio
	for _, f := range filas {
		codigo := strings.TrimSpace(f.CodMpio)
		nombre := strings.TrimSpace(f.NomMpio)
		dpto := strings.TrimSpace(f.Dpto)
		if len(codigo) != 5 || nombre == "" || dpto == "" {
			continue
		}
		departamento := codigo[:2]
		departamentos[departamento] = dpto
		municipios = append(municipios, municipio{codigo, departamento, nombre})
	}

	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	for codigo, nombre := range departamentos {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO departamentos (codigo, nombre) VALUES (?, ?) ON DUPLICATE KEY UPDATE nombre = VALUES(nombre)`,
			codigo, nombre); err != nil {
			return 0, 0, err
		}
	}
	for _, m := range municipios {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO municipios (codigo, departamento_codigo, nombre) VALUES (?, ?, ?)
			 ON DUPLICATE KEY UPDATE departamento_codigo = VALUES(departamento_codigo), nombre = VALUES(nombre)`,
			m.codigo, m.departamento, m.nombre); err != nil {
			return 0, 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return len(departamentos), len(municipios), nil
}
