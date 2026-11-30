-- 026_estabilizacion_catalogo_y_reuso.sql
-- Fuente única de verdad en MySQL: catálogo persistido de ofertas, trabajos de análisis,
-- alias anti ping-pong en postulacion_fichas, control de reintentos y reuso cross-vacante.
--
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.2 o superior).

SET time_zone = '+00:00';

-- 1. Catálogo persistido de vacantes (reemplaza vacantes_computrabajo.json y caché en memoria)
ALTER TABLE ofertas
  ADD COLUMN IF NOT EXISTS id_externo               VARCHAR(128) NULL AFTER id_computrabajo,
  ADD COLUMN IF NOT EXISTS origen                   VARCHAR(20)  NOT NULL DEFAULT 'computrabajo' AFTER slug,
  ADD COLUMN IF NOT EXISTS url_candidatos           VARCHAR(500) NULL AFTER origen,
  ADD COLUMN IF NOT EXISTS cuenta_indice            SMALLINT     NOT NULL DEFAULT 0 AFTER url_candidatos,
  ADD COLUMN IF NOT EXISTS activa_portal            TINYINT(1)   NOT NULL DEFAULT 1 AFTER excluida,
  ADD COLUMN IF NOT EXISTS total_inscritos_portal   INT UNSIGNED NULL AFTER activa_portal,
  ADD COLUMN IF NOT EXISTS estado_conteo            VARCHAR(24)  NOT NULL DEFAULT 'pendiente' AFTER total_inscritos_portal,
  ADD COLUMN IF NOT EXISTS error_conteo             VARCHAR(255) NULL AFTER estado_conteo,
  ADD COLUMN IF NOT EXISTS ultima_sincronizacion_en DATETIME(3)  NULL AFTER error_conteo;

CREATE INDEX IF NOT EXISTS ix_ofertas_origen_activa
  ON ofertas (origen, activa_portal, actualizado_en);

UPDATE ofertas
   SET id_externo = COALESCE(NULLIF(id_externo, ''), id_computrabajo),
       origen = CASE
         WHEN id_computrabajo = 'CORREOHOJASDEVIDA' THEN 'correo'
         WHEN id_computrabajo LIKE 'carpeta:%'      THEN 'carpeta'
         ELSE 'computrabajo'
       END
 WHERE id_externo IS NULL
    OR (origen = 'computrabajo' AND (id_computrabajo = 'CORREOHOJASDEVIDA' OR id_computrabajo LIKE 'carpeta:%'));

-- 2. Jobs de análisis persistidos en trabajos (reemplaza estado volátil en memoria)
ALTER TABLE trabajos
  ADD COLUMN IF NOT EXISTS clave_idempotencia VARCHAR(128) NULL AFTER opciones,
  ADD COLUMN IF NOT EXISTS iniciado_en        DATETIME(3)  NULL AFTER bloqueado_hasta,
  ADD COLUMN IF NOT EXISTS progreso_resumen   JSON         NULL AFTER resumen;

CREATE UNIQUE INDEX IF NOT EXISTS uq_trabajo_idempotencia
  ON trabajos (clave_idempotencia);
CREATE INDEX IF NOT EXISTS ix_trabajo_tipo_estado
  ON trabajos (tipo, estado, actualizado_en);
CREATE INDEX IF NOT EXISTS ix_trabajo_oferta_tipo_estado
  ON trabajos (oferta_id, tipo, estado);

-- 3. Postulaciones: clasificación de errores, backoff de reintentos, ausencias persistentes e índice por persona
ALTER TABLE postulaciones
  ADD COLUMN IF NOT EXISTS tipo_error_proceso     VARCHAR(30)      NULL AFTER error_proceso,
  ADD COLUMN IF NOT EXISTS reintentos_tecnicos    TINYINT UNSIGNED NOT NULL DEFAULT 0 AFTER tipo_error_proceso,
  ADD COLUMN IF NOT EXISTS proximo_reintento_en   DATETIME(3)      NULL AFTER reintentos_tecnicos,
  ADD COLUMN IF NOT EXISTS ausencias_consecutivas TINYINT UNSIGNED NOT NULL DEFAULT 0 AFTER proximo_reintento_en;

CREATE INDEX IF NOT EXISTS ix_postulacion_persona
  ON postulaciones (persona_id, actualizado_en);
CREATE INDEX IF NOT EXISTS ix_postulacion_reintento
  ON postulaciones (oferta_id, activa, tipo_error_proceso, proximo_reintento_en);

-- 4. Anti ping-pong de URLs/correos de una misma persona en la misma oferta
-- clave_ficha_hash almacena SHA-256 hex (64 chars) para índice UNIQUE seguro en cualquier InnoDB.
CREATE TABLE IF NOT EXISTS postulacion_fichas (
  id               BINARY(16)   NOT NULL,
  postulacion_id   BINARY(16)   NOT NULL,
  oferta_id        BINARY(16)   NOT NULL,
  clave_ficha_hash CHAR(64)     NOT NULL,
  clave_ficha      VARCHAR(500) NOT NULL,
  url_detalle      VARCHAR(500) NOT NULL,
  origen           VARCHAR(20)  NOT NULL DEFAULT 'computrabajo',
  es_principal     TINYINT(1)   NOT NULL DEFAULT 1,
  creado_en        DATETIME(3)  NOT NULL,
  visto_en         DATETIME(3)  NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_ficha_oferta_hash (oferta_id, clave_ficha_hash),
  KEY ix_ficha_postulacion (postulacion_id),
  CONSTRAINT fk_ficha_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE,
  CONSTRAINT fk_ficha_oferta      FOREIGN KEY (oferta_id)      REFERENCES ofertas (id)       ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO postulacion_fichas
  (id, postulacion_id, oferta_id, clave_ficha_hash, clave_ficha, url_detalle, origen, es_principal, creado_en, visto_en)
SELECT
  po.id, po.id, po.oferta_id,
  SHA2(LOWER(TRIM(pf.url_detalle)), 256),
  LEFT(TRIM(pf.url_detalle), 500),
  LEFT(TRIM(pf.url_detalle), 500),
  IF(o.id_computrabajo = 'CORREOHOJASDEVIDA', 'correo', 'computrabajo'),
  1, po.creado_en, po.actualizado_en
FROM postulaciones po
JOIN perfiles pf ON pf.postulacion_id = po.id
JOIN ofertas o   ON o.id = po.oferta_id
WHERE pf.url_detalle IS NOT NULL AND TRIM(pf.url_detalle) <> '';

-- 5. Trazabilidad de reuso cross-vacante y consultas por fuente/archivo
ALTER TABLE validaciones
  ADD COLUMN IF NOT EXISTS origen_reuso_id BINARY(16) NULL AFTER trabajo_id;

CREATE INDEX IF NOT EXISTS ix_validaciones_fuente_resultado
  ON validaciones (postulacion_id, fuente_codigo, resultado, consultado_en);

CREATE INDEX IF NOT EXISTS ix_archivos_postulacion_tipo_etapa
  ON archivos (postulacion_id, tipo, etapa);

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (26, '026_estabilizacion_catalogo_y_reuso', UTC_TIMESTAMP(3));
