-- 025_indice_citaciones_fecha.sql
-- Índice para leer las citaciones confirmadas de un día o una semana (validación de personal y calendario):
-- sin él, cada lista recorre toda la tabla citaciones.
--
-- Es OPCIONAL: sin ella todo funciona, solo más lento al crecer la tabla.
-- Es SEGURA DE REPETIR (CREATE INDEX IF NOT EXISTS, MariaDB 10.1.4 o superior).

CREATE INDEX IF NOT EXISTS ix_citacion_fecha ON citaciones (fecha_cita, estado);

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (25, '025_indice_citaciones_fecha', UTC_TIMESTAMP(3));
