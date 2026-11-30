-- 042_corridas_programadas.sql
-- Bitácora de las corridas programadas de Computrabajo: una fila por ventana (08:00, 12:00 y 17:00 de Colombia,
-- lunes a viernes). Solo Computrabajo corre por ventanas; el correo y los validadores siguen 24/7 y no pasan por aquí.
--
--   corridas_programadas
--     clave_ventana       identifica la ventana (ej. 'computrabajo:2026-11-27T08:00', hora local). Es ÚNICA: la misma
--                         ventana no se ejecuta dos veces aunque el servicio se reinicie.
--     origen              'programada' (no hay corridas manuales).
--     hora_programada_utc inicio de la ventana, en UTC.
--     estado              'en_curso', 'completada', 'completada_con_errores', 'omitida_solapamiento' (la ventana llegó
--                         con la anterior todavía en curso), 'detenida_alerta_portal', 'cancelada', 'error'.
--     actualizado_en      UTC; se renueva con cada avance de la corrida.
--     resumen_json        contadores de la corrida (vacantes sincronizadas y analizadas, nuevos candidatos,
--                         pendientes reintentados, errores).
--     error_mensaje       motivo del cierre cuando no fue 'completada'.
--
-- Las 'en_curso' que deja un reinicio se cierran como 'error' al arrancar. Es SEGURA DE REPETIR.

CREATE TABLE IF NOT EXISTS corridas_programadas (
  id                  BINARY(16)   NOT NULL,
  clave_ventana       VARCHAR(40)  NOT NULL,
  origen              VARCHAR(20)  NOT NULL DEFAULT 'programada',
  hora_programada_utc DATETIME     NOT NULL,
  estado              VARCHAR(32)  NOT NULL,
  iniciada_en         DATETIME(3)  NOT NULL,
  terminada_en        DATETIME(3)  NULL,
  actualizado_en      DATETIME(3)  NOT NULL,
  resumen_json        MEDIUMTEXT   NULL,
  error_mensaje       VARCHAR(500) NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_corridas_clave_ventana (clave_ventana),
  KEY ix_corridas_estado_inicio (estado, iniciada_en),
  KEY ix_corridas_hora_programada (hora_programada_utc DESC),
  CONSTRAINT ck_corridas_programadas_estado CHECK (estado IN ('en_curso', 'completada', 'completada_con_errores',
    'omitida_solapamiento', 'detenida_alerta_portal', 'cancelada', 'error'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (42, '042_corridas_programadas', UTC_TIMESTAMP(3));
