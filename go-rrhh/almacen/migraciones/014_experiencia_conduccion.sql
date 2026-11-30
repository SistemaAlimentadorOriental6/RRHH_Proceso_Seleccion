-- 014_experiencia_conduccion.sql
-- Meses trabajados como conductor, sumados de la experiencia de la hoja de vida al evaluarla con la IA.
--
--   evaluaciones_ia.experiencia_conduccion_meses  total de meses en cargos de conducción; NULL si la IA no
--                                                 devolvió experiencia (no es lo mismo que 0 meses).
--
-- Las evaluaciones anteriores a esta migración quedan en NULL hasta que se reanalicen.
-- Requiere MariaDB 10.2.22 o superior (ADD COLUMN IF NOT EXISTS). Es SEGURA DE REPETIR.

ALTER TABLE evaluaciones_ia
  ADD COLUMN IF NOT EXISTS experiencia_conduccion_meses INT UNSIGNED NULL AFTER anos_experiencia;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (14, '014_experiencia_conduccion', UTC_TIMESTAMP(3));
