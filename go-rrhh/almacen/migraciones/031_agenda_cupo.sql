-- 031_agenda_cupo.sql
-- Cantidad máxima de participantes que se pueden citar en cada día de agenda_citaciones (1 a 30).
-- Es OPCIONAL para arrancar el programa: sin ella la pantalla responde que falta aplicar esta migración.
-- Es SEGURA DE REPETIR (MariaDB 10.2 o superior). Los días ya configurados quedan con el máximo (30).

ALTER TABLE agenda_citaciones ADD COLUMN IF NOT EXISTS cupo SMALLINT UNSIGNED NOT NULL DEFAULT 30;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (31, '031_agenda_cupo', UTC_TIMESTAMP(3));
