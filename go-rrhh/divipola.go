package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"go-rrhh/almacen"
	"go-rrhh/configuracion"
)

// urlDivipola es el conjunto de departamentos y municipios de Colombia (DIVIPOLA) publicado en datos.gov.co.
const urlDivipola = "https://www.datos.gov.co/api/v3/views/82di-kkh9/query.json"

// cargarDivipola descarga departamentos y municipios de datos.gov.co y los guarda en la base. Es seguro repetirlo.
func cargarDivipola(ctx context.Context, cfg *configuracion.Configuracion) error {
	ctx, cancelar := context.WithTimeout(ctx, 3*time.Minute)
	defer cancelar()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlDivipola, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("no se pudo descargar DIVIPOLA: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("datos.gov.co respondió %d al pedir DIVIPOLA", resp.StatusCode)
	}
	var filas []almacen.FilaDivipola
	if err := json.NewDecoder(resp.Body).Decode(&filas); err != nil {
		return fmt.Errorf("la lista de DIVIPOLA llegó en un formato inesperado: %w", err)
	}
	alm := abrirAlmacen(ctx, cfg)
	defer alm.Cerrar()
	departamentos, municipios, err := alm.CargarDivipola(ctx, filas)
	if err != nil {
		return err
	}
	fmt.Printf("[OK] DIVIPOLA cargada: %d departamentos y %d municipios\n", departamentos, municipios)
	return nil
}
