-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION power_day_summary(
  configuration_identifier integer,
  day_start timestamptz,
  day_end timestamptz
) RETURNS TABLE (consumption double precision, received_intervals bigint, expected_intervals bigint)
LANGUAGE sql STABLE
AS $$
  SELECT sum(metric.value_num), count(metric.value_num), count(*)
  FROM generate_series(day_start, day_end - interval '15 minutes', interval '15 minutes')
    AS intervals(recorded_at)
  LEFT JOIN metric ON metric.configuration_id = configuration_identifier
    AND metric.recorded_at = intervals.recorded_at
    AND metric.value_num > '-Infinity'::double precision
    AND metric.value_num < 'Infinity'::double precision;
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION power_day_summary(integer, timestamptz, timestamptz);
