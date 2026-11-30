-- 032_agenda_contratos.sql
-- Calendario de firma de contrato (Configuración > Firmar contrato): mismo esquema que agenda_citaciones
-- (011 + 031), pero con sus propios días. Una fila por día que se tocó; los días sin fila están sin habilitar.
-- Es OPCIONAL para arrancar el programa: sin ella la pantalla responde que falta aplicar esta migración.
-- Es SEGURA DE REPETIR (MariaDB 10.2 o superior).

CREATE TABLE IF NOT EXISTS agenda_contratos (
  id            BINARY(16)  NOT NULL,
  fecha         DATE        NOT NULL,
  habilitado    TINYINT(1)  NOT NULL DEFAULT 0,
  hora_llegada  TIME        NULL,
  cupo          SMALLINT UNSIGNED NOT NULL DEFAULT 30,
  creado_en     DATETIME(3) NOT NULL,
  actualizado_en DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_agenda_contratos_fecha (fecha),
  CONSTRAINT ck_agenda_contratos_hora CHECK (habilitado = 0 OR hora_llegada IS NOT NULL),
  CONSTRAINT ck_agenda_contratos_sin_fin_de_semana CHECK (habilitado = 0 OR DAYOFWEEK(fecha) BETWEEN 2 AND 6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (32, '032_agenda_contratos', UTC_TIMESTAMP(3));
