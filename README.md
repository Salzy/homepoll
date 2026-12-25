# Homepoll

Modular metrics collector for the home: each module polls an external API on its own schedule, readings land in PostgreSQL, Grafana visualizes them.

```
ETA heater    (HTTP/XML)   --->  Collector (Go)  --->  PostgreSQL  --->  Grafana :3000
Salzburg Netz (HTTPS/JSON) --->        |
                                       +---> MCP over HTTP (read-only, optional)
```

## Quick start

```bash
mise install           # Go + air, goose, golangci-lint, govulncheck (mise.toml)
make up                # PostgreSQL + Grafana
DRY_RUN=true make dev  # mock data, no external systems
```

Grafana: http://localhost:3000 (`admin` / `GRAFANA_PASSWORD`, default `admin`).

## How it works

- One `configuration` row per metric: `module`, `name`, `path`, `type` (`numeric` / `text`), `poll_interval` (seconds). Seeded in `internal/db/migrations/00001_init.sql`.
- The collector groups metrics by interval and batch-inserts readings into `metric`.
- Migrations (goose) are embedded and applied on startup.
- New system = enum value + `configuration` rows (migration) + fetcher + a case in `cmd/collector/main.go`.

## Modules

| Module   | System                   | Fetch                                                               | Docs                                                                                                                                    |
| -------- | ------------------------ | ------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| `HEATER` | ETA ePE 9kW (ETAtouch)   | `GET /user/var<path>`, one value per call                           | [ETAtouch REST API](https://www.meineta.at/javax.faces.resource/downloads/ETA-RESTful-v1.2.pdf.xhtml?ln=default&v=0)                    |
| `POWER`  | Salzburg Netz grid meter | `POST /api/v1/profile`, last 7 days of 15-minute samples each day   | [API description](https://www.salzburgnetz.at/content/dam/salzburgnetz/dokumente/service/Programmierschnittstelle_Beschreibung_API.pdf) |
| `MOCK`   | -                        | `DRY_RUN=true` replaces every module with random values             | -                                                                                                                                       |

**HEATER**

- Find paths for your installation at `http://<ETA_HOST>:8080/user/menu`.
- Numeric metrics store element body / `scaleFactor`; text metrics store `strValue`.
- Unavailable displays (`xxx` or `---`) leave gaps even if the body contains an old value.
- Polling groups share ten request slots per second. Samples in one group share the poll start time, so allow several seconds of skew when comparing pump and pressure changes.
- Use `heat_meter_flow` with the heat meter supply and return temperatures for hydraulic diagnostics. The radiator circuit has a separate flow temperature. Use changes in `hot_water_volume` to capture draws between instantaneous flow samples.
- Buffer consumer numbers follow the installation menu. Check the assignments on the controller before attributing requests to individual circuits.
- The heater dashboard includes a filterable snapshot at the selected end time. It flags readings older than two polling intervals and keeps missing readings visible.
- Values keep the heater's unit (`full_load_hours` is seconds; the dashboard converts).

**POWER**

- `path` is the OBIS series id `1-1:1.9.0`; account and meter come from `POWER_GPNR` / `POWER_ZP` (Salzburg Netz portal).
- The collector requests the last 7 days at noon Vienna time. An incomplete or failed import gets one retry at 16:00 that day. A collector restarted between noon and 16:00 checks stored coverage at 16:00 and requests data if yesterday is incomplete.
- Unavailable, malformed, and non-finite readings are skipped. Days with only zero readings are held back until a later fetch finds consumption on that day. Individual zero readings are stored alongside consumption, and later fetches apply numeric corrections.

| Metric                                              | Module | Unit | Interval (s) |
| --------------------------------------------------- | ------ | ---- | ------------ |
| `total_consumption`                                 | HEATER | kg   | 900          |
| `heat_energy`                                       | HEATER | kWh  | 900          |
| `full_load_hours`                                   | HEATER | s    | 900          |
| `heating_cycles`, `ignitions`, `buffer_load_cycles` | HEATER | -    | 900          |
| `buffer_charge`                                     | HEATER | %    | 300          |
| `outside_temperature`                               | HEATER | C    | 300          |
| `boiler_mode` (text)                                | HEATER | -    | 60           |
| `boiler_temperature`                                | HEATER | C    | 60           |
| `flow_temperature`                                  | HEATER | C    | 60           |
| `heating_circuit_mode` (text)                       | HEATER | -    | 60           |
| `heating_circuit_pump` (text)                       | HEATER | -    | 60           |
| `heating_curve_temperature`                         | HEATER | C    | 60           |
| `filtered_outside_temperature`                      | HEATER | C    | 300          |
| `heating_curve_at_plus_10`                          | HEATER | C    | 900          |
| `heating_curve_at_minus_10`                         | HEATER | C    | 900          |
| `heating_curve_slider`                              | HEATER | %    | 900          |
| `flow_setback`                                      | HEATER | K    | 900          |
| `heating_limit`                                     | HEATER | C    | 900          |
| `setback_limit`                                     | HEATER | C    | 900          |
| `buffer_top_temperature`                            | HEATER | C    | 300          |
| `buffer_upper_middle_temperature`                   | HEATER | C    | 300          |
| `buffer_lower_middle_temperature`                   | HEATER | C    | 300          |
| `buffer_bottom_temperature`                         | HEATER | C    | 300          |
| `buffer_top_target`                                 | HEATER | C    | 300          |
| `boiler_return_temperature`                         | HEATER | C    | 300          |
| `flue_gas_chamber_temperature`                      | HEATER | C    | 300          |
| `hot_water_volume`                                  | HEATER | m³   | 300          |
| `hot_water_temperature`                             | HEATER | C    | 60           |
| `hot_water_target`                                  | HEATER | C    | 900          |
| `hot_water_mode` (text)                             | HEATER | -    | 60           |
| `boiler_pressure`                                   | HEATER | bar  | 60           |
| `boiler_pump_output`                                | HEATER | %    | 60           |
| `requested_power` (0 while idle)                    | HEATER | kW   | 60           |
| `exhaust_fan`                                       | HEATER | rpm  | 60           |
| `boiler_pump_mode` (text)                           | HEATER | -    | 60           |
| `heat_meter_flow`                                   | HEATER | m³/h | 60           |
| `heat_meter_supply_temperature`                     | HEATER | C    | 60           |
| `heat_meter_return_temperature`                     | HEATER | C    | 60           |
| `boiler_return_target`                              | HEATER | C    | 300          |
| `boiler_temperature_target`                         | HEATER | C    | 60           |
| `requested_temperature`                             | HEATER | C    | 60           |
| `boiler_power_target`                               | HEATER | kW   | 60           |
| `firing_rate`                                       | HEATER | %    | 60           |
| `pellet_feed_output`                                | HEATER | %    | 60           |
| `combustion_differential_pressure`                  | HEATER | Pa   | 60           |
| `residual_oxygen`                                   | HEATER | %    | 60           |
| `residual_oxygen_target`                            | HEATER | %    | 60           |
| `igniter_state` (text)                              | HEATER | -    | 10           |
| `grate_state` (text)                                | HEATER | -    | 300          |
| `ash_removal_mode` (text)                           | HEATER | -    | 300          |
| `last_ignition_duration`                            | HEATER | s    | 900          |
| `igniter_runtime`                                   | HEATER | s    | 900          |
| `stoker_runtime`                                    | HEATER | s    | 900          |
| `ash_removal_runtime`                               | HEATER | s    | 900          |
| `exchanger_cleaning_runtime`                        | HEATER | s    | 900          |
| `suction_turbine_runtime`                           | HEATER | s    | 900          |
| `full_load_since_cleaning`                          | HEATER | s    | 900          |
| `full_load_since_service`                           | HEATER | s    | 900          |
| `temperature_limiter_trips`                         | HEATER | -    | 900          |
| `safety_pump_starts`                                | HEATER | -    | 900          |
| `safety_pump_runtime`                               | HEATER | s    | 900          |
| `low_return_events`                                 | HEATER | -    | 900          |
| `pellet_hopper_level`                               | HEATER | kg   | 300          |
| `pellets_since_ash_removal`                         | HEATER | kg   | 900          |
| `pellets_since_ash_box_emptied`                     | HEATER | kg   | 900          |
| `pellet_stock`                                      | HEATER | kg   | 900          |
| `pellet_extraction_mode` (text)                     | HEATER | -    | 300          |
| `extraction_screw_runtime`                          | HEATER | s    | 900          |
| `boiler_electrical_energy`                          | HEATER | kWh  | 900          |
| `heating_system_electrical_energy`                  | HEATER | kWh  | 900          |
| `boiler_electrical_power`                           | HEATER | W    | 10           |
| `hydraulic_electrical_power`                        | HEATER | W    | 10           |
| `mains_voltage`                                     | HEATER | V    | 300          |
| `hot_water_flow`                                    | HEATER | l/min | 60           |
| `hot_water_primary_supply`                          | HEATER | C    | 60           |
| `hot_water_primary_return`                          | HEATER | C    | 60           |
| `hot_water_buffer_pump_output`                      | HEATER | %    | 60           |
| `hot_water_mixing_pump_output`                      | HEATER | %    | 60           |
| `hot_water_buffer_pump_runtime`                     | HEATER | s    | 900          |
| `hot_water_mixing_pump_runtime`                     | HEATER | s    | 900          |
| `hot_water_venting_cycles`                          | HEATER | -    | 900          |
| `heating_circuit_load`                              | HEATER | W    | 300          |
| `heating_circuit_operation` (text)                  | HEATER | -    | 300          |
| `buffer_mode` (text)                                | HEATER | -    | 60           |
| `buffer_consumer_1_demand` (text)                   | HEATER | -    | 60           |
| `buffer_consumer_1_target`                          | HEATER | C    | 60           |
| `buffer_consumer_2_demand` (text)                   | HEATER | -    | 60           |
| `buffer_consumer_2_target`                          | HEATER | C    | 60           |
| `boiler_pressure_minimum`                           | HEATER | bar  | 3600         |
| `boiler_pressure_refill`                            | HEATER | bar  | 3600         |
| `boiler_pressure_maximum`                           | HEATER | bar  | 3600         |
| `boiler_minimum_flow`                               | HEATER | m³/h | 3600         |
| `boiler_minimum_runtime`                            | HEATER | s    | 3600         |
| `boiler_minimum_power`                              | HEATER | kW   | 3600         |
| `boiler_maximum_power`                              | HEATER | kW   | 3600         |
| `pellet_consumption_correction`                     | HEATER | %    | 3600         |
| `ash_box_emptying_threshold`                        | HEATER | kg   | 3600         |
| `pellet_stock_warning`                              | HEATER | kg   | 3600         |
| `low_heating_curve_mode` (text)                     | HEATER | -    | 3600         |
| `heating_curve_cutoff`                              | HEATER | C    | 3600         |
| `flow_temperature_maximum`                          | HEATER | C    | 3600         |
| `hot_water_priority` (text)                         | HEATER | -    | 3600         |
| `buffer_volume`                                     | HEATER | l    | 3600         |
| `buffer_effective_volume`                           | HEATER | l    | 3600         |
| `buffer_charge_duration_target`                     | HEATER | s    | 3600         |
| `buffer_minimum_temperature`                        | HEATER | C    | 3600         |
| `buffer_stop_temperature`                           | HEATER | C    | 3600         |
| `buffer_top_hysteresis`                             | HEATER | K    | 3600         |
| `buffer_extra_charge_schedule` (text)               | HEATER | -    | 3600         |
| `buffer_complete_charge` (text)                     | HEATER | -    | 3600         |
| `electricity_consumption`                           | POWER  | kWh  | 86400        |

### ETA electricity dashboard

Open **Homepoll - ETA electricity** (`homepoll-eta-electricity`) for the heating installation. The existing Power dashboard covers the household grid meter.

- Power, ignition, suction and extraction motor current are sampled together every ten seconds. These are sequential requests so brief transitions can be missed.
- The event table estimates gross boiler watt-hours during observed ignition and suction runs. It includes concurrent boiler loads. Component channels overlap with the mains measurements and are never added to them.
- Consumption and cost use paired changes in the boiler and auxiliary energy counters. Both samples must be in range. Missing pairs, resets and gaps over 22.5 minutes are excluded. The daily breakdown uses the Vienna date of the interval end. The editable price defaults to the same example rate as the household dashboard.
- The electrical diagnostics table includes all individual inputs, switches, fuses and outputs. Terminal names follow the ETA menu. Signal frequencies are sensor readings, not mains frequency.

| Additional electrical metric | Unit | Interval (s) |
| --- | --- | --- |
| `electrical_line_neutral` | text | 300 |
| `electrical_drive_supply` | text | 300 |
| `electrical_fuse_f12` | text | 300 |
| `electrical_fuse_f14` | text | 300 |
| `electrical_fuse_f15` | text | 300 |
| `electrical_fuse_f16` | text | 300 |
| `electrical_switch_s143` | text | 300 |
| `electrical_switch_s142` | text | 300 |
| `electrical_switch_s145_service` | text | 300 |
| `electrical_switch_s149_cover` | text | 300 |
| `electrical_switch_s145_limiter` | text | 300 |
| `electrical_input_s701` | text | 300 |
| `electrical_voltage_s701` | V | 300 |
| `electrical_voltage_s701_air` | V | 300 |
| `electrical_voltage_s702_air` | V | 300 |
| `electrical_frequency_s703` | Hz | 300 |
| `electrical_voltage_s703` | V | 300 |
| `electrical_input_s714` | text | 300 |
| `electrical_input_s715` | text | 300 |
| `electrical_input_s715_2` | text | 300 |
| `electrical_frequency_s716` | Hz | 300 |
| `electrical_heat_supply` | text | 300 |
| `electrical_output_s144` | text | 60 |
| `electrical_direction_s144` | text | 60 |
| `electrical_current_s144` | A | 60 |
| `electrical_power_s144` | W | 60 |
| `electrical_power_factor_s144` | - | 60 |
| `electrical_suction_output` | text | 10 |
| `electrical_current_s152` | A | 60 |
| `electrical_power_s152` | W | 60 |
| `electrical_oxygen_sensor_resistance` | Ohm | 300 |
| `electrical_oxygen_heater_voltage` | V | 60 |
| `electrical_oxygen_signal` | mV | 300 |
| `electrical_oxygen_corrected_signal` | mV | 300 |
| `electrical_igniter_current` | A | 10 |
| `electrical_extraction_motor_current` | A | 10 |
| `electrical_extraction_motor_minimum_current` | A | 3600 |
| `electrical_extraction_motor_rated_current` | A | 3600 |
| `electrical_extraction_motor_maximum_current` | A | 3600 |
| `electrical_extraction_motor_heating` | % | 300 |
| `electrical_voltage_s513` | V | 300 |
| `electrical_voltage_s514` | V | 300 |
| `electrical_voltage_s515` | V | 300 |
| `electrical_voltage_s516` | V | 300 |
| `electrical_input_s513` | text | 300 |
| `electrical_input_s514` | text | 300 |
| `electrical_input_s515` | text | 300 |
| `electrical_input_s516` | text | 300 |
| `electrical_output_s2` | text | 300 |
| `electrical_output_s3` | text | 300 |
| `electrical_output_s4` | text | 300 |
| `electrical_output_s5` | text | 300 |
| `electrical_output_s10` | text | 300 |
| `electrical_output_s6_la` | text | 300 |
| `electrical_output_s6_lz` | text | 300 |
| `electrical_output_s8_la` | text | 300 |
| `electrical_output_s8_lz` | text | 300 |
| `electrical_output_s7` | text | 300 |
| `electrical_output_s149` | text | 300 |
| `electrical_output_s152` | text | 300 |
| `electrical_output_s153` | text | 300 |
| `electrical_output_s150_a` | text | 300 |
| `electrical_output_s150_z` | text | 300 |
| `electrical_output_s147` | text | 300 |
| `electrical_output_s151` | text | 300 |
| `electrical_suction_turbine` | text | 10 |
| `electrical_ignition_monitor` | text | 60 |

## Configuration (`.env`)

| Variable                                                  | Default                                                     | Notes                                                         |
| --------------------------------------------------------- | ----------------------------------------------------------- | ------------------------------------------------------------- |
| `DRY_RUN`                                                 | `false`                                                     | Mock data for every module                                    |
| `POSTGRES_HOST` / `_PORT` / `_USER` / `_PASSWORD` / `_DB` | `localhost` / `5432` / `homepoll` / `homepoll` / `homepoll` |                                                               |
| `POSTGRES_SSLMODE`                                        | `disable`                                                   |                                                               |
| `GRAFANA_PASSWORD`                                        | `admin`                                                     |                                                               |
| `ETA_HOST` / `ETA_PORT`                                   | `192.168.1.142` / `8080`                                    |                                                               |
| `POWER_HOST`                                              | `https://api.salzburgnetz.at`                               |                                                               |
| `POWER_TOKEN`, `POWER_GPNR`, `POWER_ZP`                   | -                                                           | Required for POWER                                            |
| `MCP_ADDR`                                                | -                                                           | Serve MCP over HTTP, e.g. `127.0.0.1:8080`; empty disables it |
| `MCP_TOKEN`                                               | -                                                           | Required with `MCP_ADDR`                                      |

## Grafana

Dashboards as code in `grafana/`: **Heater** (pellets, runtime, ignitions, mode, power, temperatures, boiler water pressure and pump output, cost) and **Power** (daily and 15-minute consumption, cost). Yesterday's power totals show the number of received and expected intervals and identify missing or partial data. The heater cost table shows the average measured outside temperature for each day, or each month for ranges longer than 62 days. Heat output is the average power between energy readings, with gaps for counter resets and intervals over 22.5 minutes at the default polling rate.

## MCP server

Read-only [MCP](https://modelcontextprotocol.io) access to the stored metrics, served by the running collector at `POST /mcp` when `MCP_ADDR` is set.

| Tool           | Purpose                                                                                                         |
| -------------- | --------------------------------------------------------------------------------------------------------------- |
| `list_metrics` | All metrics with module, description, unit, type, interval                                                      |
| `query_metric` | Readings of one metric, newest first; optional `module`, `from` / `to` (RFC 3339), `limit` (default 1, max 500) |

Bearer token required, requests with an `Origin` header refused. Plain HTTP: bind to loopback, Tailscale or a trusted LAN, never `0.0.0.0` on an untrusted network.

```bash
MCP_ADDR=127.0.0.1:8080 MCP_TOKEN=$(openssl rand -hex 32) make dev
claude mcp add --transport http homepoll http://127.0.0.1:8080/mcp \
  --header "Authorization: Bearer $MCP_TOKEN"
```

## Development

| Command                        | Does                                                                             |
| ------------------------------ | -------------------------------------------------------------------------------- |
| `make dev` / `make build`      | Live reload (air, loads `.env`) / build once                                     |
| `make test` / `make test-all`  | Unit tests / plus DB integration tests (needs `make up`, or `TEST_DATABASE_URL`) |
| `make lint` / `make vuln`      | golangci-lint (`.golangci.yml`, includes the format check) / govulncheck         |
| `make fmt`                     | gofmt + goimports + wrap at 100 columns                                          |
| `make migrate-create NAME=...` | New goose migration                                                              |
| `make up` / `make down`        | Local PostgreSQL + Grafana                                                       |
| `make docker`                  | Container image (`IMAGE=name:tag`)                                               |

Database integration tests require a successful connection when `TEST_DATABASE_URL` is set. Otherwise, they try the local Compose database and skip if it is unavailable.

CI builds the collector from the pull request base or the commit before a push and verifies it can write a fresh reading after a candidate migration and failed readiness check. To run that test locally, set `PREVIOUS_COLLECTOR_BINARY` and `CANDIDATE_COLLECTOR_BINARY` to the absolute paths of the two executables before running `make test-all`.

## CI/CD

The deploy verifies that the new collector stays up and stores a boiler temperature after startup. If verification fails, the job fails and restores the previous container when available. Grafana is updated after the collector passes the check.

Collector rollback keeps the database at the migrated version. Use additive changes during the rollback window. Remove old schema or change the meaning of existing metrics only after older collectors and dashboards can be retired.

`.github/workflows/ci.yml`: lint, govulncheck and test every push and PR; on `main`, build the image (`PLATFORMS`, default `linux/amd64`) to GHCR and deploy over SSH via Tailscale. `.github/workflows/codeql.yml`: CodeQL security and quality scan of the Go code and the workflows on every push, PR, and weekly; findings appear under the repository's Security tab.

- Secrets: `DEPLOY_SSH_KEY`, `TS_OAUTH_CLIENT_ID`, `TS_OAUTH_SECRET`, `POSTGRES_PASSWORD`, `GRAFANA_PASSWORD`, `POWER_TOKEN`, `POWER_GPNR`, `POWER_ZP`, `MCP_TOKEN` (only with `MCP_PUBLISH`).
- Variables: `DEPLOY_HOST`, `DEPLOY_USER`, `GRAFANA_PATH` (host dir with `provisioning/` and `dashboards/`, mounted by the host's Grafana), `POSTGRES_HOST=postgres`; optional `POSTGRES_PORT`, `POSTGRES_USER`, `POSTGRES_DB`, `ETA_HOST`, `ETA_PORT`, `POWER_HOST`, `GRAFANA_URL` (default `http://localhost:3000`), `GRAFANA_USER` (Grafana server admin, default `admin`), `PLATFORMS`, `DOCKER_NETWORK` (default `host`), `MCP_PUBLISH` (comma-separated host addresses for MCP, e.g. `<tailscale-ip>:8080,<lan-ip>:8080`, only one with `host` networking; empty disables MCP).
- The Grafana datasource reads `HOMEPOLL_DB_HOST`, `_PORT`, `_USER`, `_PASSWORD`, `_NAME` from Grafana's environment.

## License

Copyright (C) 2026 Philipp Brandauer. AGPL v3, see [LICENSE](LICENSE).
