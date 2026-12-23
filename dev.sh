#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")" && pwd -P)
cd "$root"
logs="$root/tmp/logs"
state="$root/tmp/_work/services"
export TMPDIR="$root/tmp/_work"
unset TAGTUNE_LIVE TAGTUNE_PREVIEWS

usage() {
    cat <<'HELP'
用法：./dev.sh <子命令> 或 ./dev.sh -h | --help

  dev [start|stop|restart]       后台运行桌面应用和原生预览，默认 start
  frontend [start|stop|restart]  后台刷新原生界面预览，默认 start
                                 http://127.0.0.1:9961/（需要 python3）
  build [release|debug]          打包 macOS arm64 应用及 DMG，默认 release
  install                        按 go.mod 和 go.sum 下载并校验依赖
  check                          MyGo doctor、MyGo vet 和 Go vet
  test                           全部离线测试，启用竞态检查
  test-live                      串行联网测试音乐源和 GitHub 发布页
  test-ui                        界面测试并生成 tmp/previews/current 下的截图
  logs [app|子命令] [-f|--follow]  查看末尾 100 行，默认 app（同 dev）

无参数显示帮助，无效参数退出码为 2。可在任意目录运行。
命令日志保存在 tmp/logs/，每次运行覆盖。dev stop 仅关闭自己启动的预览。
HELP
}

fail() { printf '%s\n' "$*" >&2; exit 1; }
invalid() { printf '子命令或参数无效，请查看 ./dev.sh -h。\n' >&2; exit 2; }
require() { command -v "$1" >/dev/null || fail "未找到 $1，请检查 PATH。"; }

render() {
    TAGTUNE_PREVIEWS="$root/tmp/previews/frontend" go test -count=1 -run 'TestRender|TestMatchCoverPreview' ./internal/desktop
}

preview() {
    local dir="$root/tmp/previews/frontend" marker="$state/frontend.stamp" server
    mkdir -p "$dir"
    touch "$marker"
    render
    python3 -u -m http.server 9961 --bind 127.0.0.1 --directory "$dir" &
    server=$!
    trap 'kill "$server" 2>/dev/null || true' EXIT
    while kill -0 "$server" 2>/dev/null; do
        sleep 1
        if [[ -n $(find internal main.go mygo.json -type f -newer "$marker" -print -quit) ]]; then
            touch "$marker"
            render || printf '预览失败，修改代码后重试。\n'
        fi
    done
    wait "$server"
}

if [[ $# == 0 || ( $# == 1 && ( $1 == -h || $1 == --help ) ) ]]; then
    usage
    exit 0
fi

name=$1
shift
case "$name" in
    dev|frontend)
        [[ $# -le 1 ]] || invalid
        action=${1-start}
        case "$action" in start|stop|restart) ;; *) invalid ;; esac
        ;;
    build)
        [[ $# -le 1 ]] || invalid
        mode=${1-release}
        case "$mode" in release|debug) ;; *) invalid ;; esac
        ;;
    logs)
        follow=false
        if [[ $# -gt 0 && ( ${!#} == -f || ${!#} == --follow ) ]]; then
            follow=true
            set -- "${@:1:$#-1}"
        fi
        [[ $# -le 1 ]] || invalid
        source_name=${1-app}
        case "$source_name" in
            app) source_name=dev ;;
            dev|frontend|build|install|check|test|test-live|test-ui) ;;
            *) invalid ;;
        esac
        file="$logs/$source_name.log"
        [[ -f $file ]] || fail "尚无日志 $file，请先运行对应命令。"
        printf '日志 %s\n' "$file"
        if $follow; then exec tail -n 100 -f "$file"; fi
        exec tail -n 100 "$file"
        ;;
    install|check|test|test-live|test-ui) [[ $# == 0 ]] || invalid ;;
    __run)
        [[ ${TAGTUNE_WORKER-} == "$root" && $# == 1 ]] || invalid
        case "$1" in
            dev) go tool mygo dev -skip-dev-command ;;
            frontend) preview ;;
            *) invalid ;;
        esac
        exit 0
        ;;
    *) invalid ;;
esac

mkdir -p "$logs" "$state"
running() {
    local file="$state/$1.pid" stamp line
    pid= owned=
    [[ -f $file ]] || return 1
    IFS='|' read -r pid stamp owned < "$file" || fail "无法读取 $file"
    [[ $pid =~ ^[1-9][0-9]+$ && -n $stamp ]] || fail "无效的进程记录 $file"
    if [[ $(ps -p "$pid" -o lstart= 2>/dev/null) != "$stamp" ]]; then
        rm -f "$file"
        if [[ $1 == dev ]]; then stop_owned_preview "$owned"; fi
        return 1
    fi
    line=$(ps -ww -p "$pid" -o command=)
    [[ $line == *"bash $root/dev.sh __run $1" && $(ps -p "$pid" -o pgid=) -eq $pid ]] ||
        fail "进程 $pid 与 $file 不匹配，已停止操作。"
}

stop_owned_preview() {
    local pid owned
    if [[ -n $1 ]] && running frontend && [[ $pid == "$1" ]]; then
        stop_service frontend
    fi
}

stop_service() {
    local service=$1 pid owned attempt
    if ! running "$service"; then
        printf '%s 未运行。\n' "$service"
        return
    fi
    kill -TERM -- "-$pid" 2>/dev/null || true
    for attempt in {1..100}; do
        kill -0 -- "-$pid" 2>/dev/null || break
        sleep 0.1
    done
    if kill -0 -- "-$pid" 2>/dev/null; then fail "$service 停止超时。"; fi
    rm -f "$state/$service.pid"
    printf '已停止 %s (PID %s)。\n' "$service" "$pid"
    if [[ $service == dev ]]; then stop_owned_preview "$owned"; fi
}

start_service() {
    local service=$1 pid owned='' target stamp attempt file="$logs/$1.log"
    if running "$service"; then
        printf '%s 正在运行 (PID %s)。\n' "$service" "$pid"
        return
    fi
    require go
    if [[ $service == frontend ]]; then
        require python3
        require lsof
        if lsof -nP -iTCP:9961 -sTCP:LISTEN -t >/dev/null; then fail '端口 9961 已占用。'; fi
    elif ! running frontend; then
        start_service frontend
        owned=$started_pid
    fi
    set -m
    TAGTUNE_WORKER="$root" nohup bash "$root/dev.sh" __run "$service" > "$file" 2>&1 </dev/null &
    target=$!
    set +m
    stamp=$(ps -p "$target" -o lstart=)
    printf '%s|%s|%s\n' "$target" "$stamp" "$owned" > "$state/$service.pid"
    for attempt in {1..300}; do
        sleep 0.2
        kill -0 "$target" 2>/dev/null || break
        if [[ $service == dev ]]; then
            grep -q 'Watching for changes' "$file" || continue
        else
            grep -q 'Serving HTTP on 127.0.0.1 port 9961' "$file" || continue
        fi
        started_pid=$target
        printf '已启动 %s (PID %s)，日志 %s\n' "$service" "$target" "$file"
        return
    done
    stop_service "$service"
    fail "$service 启动失败，请查看 $file。"
}

if [[ $name == dev || $name == frontend ]]; then
    mkdir "$state/lock" 2>/dev/null || fail '已有服务管理操作在运行。'
    trap 'rmdir "$state/lock"' EXIT
    if [[ $action != start ]]; then stop_service "$name"; fi
    if [[ $action != stop ]]; then start_service "$name"; fi
    exit 0
fi

require go
log="$logs/$name.log"
: > "$log"
printf '日志 %s\n' "$log"
run() {
    printf '> %s\n' "$*" | tee -a "$log"
    "$@" 2>&1 | tee -a "$log"
}
case "$name" in
    build)
        args=(go tool mygo build -platform darwin/arm64 -o "build/$mode")
        if [[ $mode == debug ]]; then args+=(-debug); fi
        run "${args[@]}"
        ;;
    install) run go mod download; run go mod verify ;;
    check) run go tool mygo doctor; run go tool mygo vet; run go vet ./... ;;
    test) run go test -race -count=1 ./... ;;
    test-live) TAGTUNE_LIVE=1 run go test -count=1 -p 1 -parallel 1 -timeout 30m -v -run '^TestLive' ./... ;;
    test-ui) TAGTUNE_PREVIEWS="$root/tmp/previews/current" run go test -count=1 ./internal/desktop ;;
esac
