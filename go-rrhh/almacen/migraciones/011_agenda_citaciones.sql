-- 011_agenda_citaciones.sql
-- Calendario de citaciones que se configura en Configuración > Parámetros citaciones.
-- Una fila por día que se tocó: los días sin fila están sin habilitar.
--
--   fecha         día del calendario (sin hora)
--   habilitado    si las personas pueden agendar ese día
--   hora_llegada  hora a la que deben presentarse (solo si el día está habilitado)
--
-- Reglas que hace cumplir la base además del programa: no hay días de fin de semana habilitados
-- (DAYOFWEEK 1 = domingo, 7 = sábado) y un día habilitado siempre tiene hora.
-- Es OPCIONAL para arrancar el programa: sin ella la pantalla responde que falta aplicar esta migración.
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.2 o superior, que aplica los CHECK).

CREATE TABLE IF NOT EXISTS agenda_citaciones (
  id            BINARY(16)  NOT NULL,
  fecha         DATE        NOT NULL,
  habilitado    TINYINT(1)  NOT NULL DEFAULT 0,
  hora_llegada  TIME        NULL,
  creado_en     DATETIME(3) NOT NULL,
  actualizado_en DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_agenda_citaciones_fecha (fecha),
  CONSTRAINT ck_agenda_habilitado_hora CHECK (habilitado = 0 OR hora_llegada IS NOT NULL),
  CONSTRAINT ck_agenda_sin_fin_de_semana CHECK (habilitado = 0 OR DAYOFWEEK(fecha) BETWEEN 2 AND 6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (11, '011_agenda_citaciones', UTC_TIMESTAMP(3));
