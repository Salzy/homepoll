#!/bin/sh
set -eu

collector_name=homepoll-collector
backup_name=homepoll-collector-previous
image="ghcr.io/salzy/homepoll:$DEPLOY_COMMIT"

container_named() {
  docker container ls --all --filter "name=^/$1$" --no-trunc --quiet
}

collector_started_at() {
  state=$(docker inspect --format '{{.State.Running}} {{.RestartCount}} {{.State.StartedAt}}' "$1") || return 1
  case "$state" in
    'true 0 '*) printf '%s\n' "${state#true 0 }" ;;
    *) printf 'New collector stopped or restarted (%s).\n' "$state" >&2; return 1 ;;
  esac
}

restore_previous_collector() {
  status=$?
  trap - EXIT HUP INT TERM
  docker rm --force "$candidate" >/dev/null || printf 'Could not remove the failed collector.\n' >&2
  if [ "$previous_renamed" = true ]; then
    if docker rename "$previous" "$collector_name" && docker start "$previous"; then
      printf 'Restored the previous collector.\n' >&2
    else
      printf 'Could not restore the previous collector (%s).\n' "$previous" >&2
    fi
  fi
  exit "$status"
}

set --
publish=${MCP_PUBLISH:-}
if [ "$DOCKER_NETWORK" = host ]; then
  case "$publish" in
    *,*) printf 'MCP_PUBLISH supports only one address with host networking.\n' >&2; exit 1 ;;
    ?*) set -- -e MCP_ADDR="$publish" -e MCP_TOKEN ;;
  esac
elif [ -n "$publish" ]; then
  set -- -e MCP_ADDR=:8080 -e MCP_TOKEN
  while :; do
    address=${publish%%,*}
    if [ -z "$address" ]; then
      printf 'MCP_PUBLISH contains an empty address.\n' >&2
      exit 1
    fi
    set -- "$@" -p "$address:8080"
    case "$publish" in
      *,*) publish=${publish#*,} ;;
      *) break ;;
    esac
  done
fi

if [ -n "${NETATMO_DIRECTORY:-}" ]; then
  set -- "$@" --mount "type=bind,src=$NETATMO_DIRECTORY,dst=/netatmo" -e NETATMO_DIRECTORY=/netatmo
fi

printf '%s\n' "$GHCR_TOKEN" | docker login ghcr.io -u "$DEPLOY_ACTOR" --password-stdin
docker pull "$image"

previous=$(container_named "$collector_name")
backup=$(container_named "$backup_name")
if [ -z "$previous" ] && [ -n "$backup" ]; then
  # An interrupted deployment may have left only the rollback container.
  docker rename "$backup" "$collector_name"
  docker start "$backup"
  previous="$backup"
  backup=
fi

# Create the replacement before stopping the current collector. Its network
# ports are bound when it starts.
candidate=$(docker create \
  --restart unless-stopped \
  --network "$DOCKER_NETWORK" \
  -e POSTGRES_HOST \
  -e POSTGRES_PORT \
  -e POSTGRES_USER \
  -e POSTGRES_PASSWORD \
  -e POSTGRES_DB \
  -e ETA_HOST \
  -e ETA_PORT \
  -e POWER_HOST \
  -e POWER_TOKEN \
  -e POWER_GPNR \
  -e POWER_ZP \
  "$@" \
  "$image")
previous_renamed=false
trap restore_previous_collector EXIT
trap 'exit 1' HUP INT TERM

retired_image=
previous_image=
if [ -n "$previous" ]; then
  previous_image=$(docker inspect --format '{{.Config.Image}}' "$previous")
  if [ -n "$backup" ]; then
    retired_image=$(docker inspect --format '{{.Config.Image}}' "$backup")
    docker rm "$backup"
  fi
  docker rename "$previous" "$backup_name"
  previous_renamed=true
  docker stop "$previous"
fi
docker rename "$candidate" "$collector_name"
docker start "$candidate"

printf 'Waiting for a fresh boiler temperature reading.\n'
attempt=1
while :; do
  started_at=$(collector_started_at "$candidate")
  if docker exec "$candidate" /collector check-heater-reading "$started_at"; then
    collector_started_at "$candidate" >/dev/null
    break
  fi
  if [ "$attempt" -eq 24 ]; then
    printf 'Collector did not record a fresh boiler temperature.\n' >&2
    exit 1
  fi
  attempt=$((attempt + 1))
  sleep 5
done

trap - EXIT HUP INT TERM
printf 'Collector is running and recording boiler temperature.\n'

# Keep the stopped previous collector and its image for a later rollback.
case "$retired_image" in
  ghcr.io/salzy/homepoll:*)
    if [ "$retired_image" != "$image" ] && [ "$retired_image" != "$previous_image" ]; then
      docker image rm "$retired_image" || printf 'Could not remove the older collector image.\n' >&2
    fi
    ;;
esac
