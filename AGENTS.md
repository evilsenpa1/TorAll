> Это зеркало корневого `../AGENTS.md` для истории репозитория.
> Канонический файл, который читают агенты: `../AGENTS.md`.
> При изменении правил синхронизируйте оба файла.

# AGENTS.md — TorAll

Этот файл — единственный источник правды по продукту и плану разработки.
Любой агент/разработчик перед изменениями читает его целиком и обновляет при
смене решений (раздел «Журнал решений»).

Дата фиксации: 2026-12-05.

---

## 1. Что делаем

TorAll — десктопное приложение для Ubuntu и Kubuntu, которое одним переключателем
включает и выключает прозрачный Tor для всего трафика системы.

Главная идея: пользователь не лазит по консолям, torrc и nftables. Он видит
тумблер, статус и кнопку проверки. Всё остальное делает привилегированный демон.

Два интерфейса:

- **GUI** — трей + окно настроек (KDE/Plasma в приоритете).
- **CLI** — те же операции для скриптов и серверов.

### Продуктовое обещание

1. Пока щит включён, TCP-трафик не уходит мимо Tor, DNS не утекает, IPv6 закрыт,
   UDP не ходит напрямую.
2. Если Tor падает или демон убивают — трафик блокируется (fail-closed), а не
   открывается.
3. Выключение возвращает систему в исходное состояние, включая DNS.

### Чего приложение НЕ обещает

- Анонимность человека. Fingerprint браузера, cookies, логины, привычки и
  malware приложение не исправляет.
- Работу UDP через Tor (QUIC/HTTP3, WireGuard, игры, VoIP, NTP).
- Защиту от root-malware, compromised kernel, холодной загрузки, DMA.
- Замену Whonix/Qubes для сильных моделей угроз.

Эти ограничения должны быть явно показаны в UI (раздел «О защите»), а не спрятаны.

---

## 2. Зафиксированные решения

| # | Решение | Статус |
|---|---------|--------|
| D1 | v1 = только режим «весь трафик», один инстанс Tor | зафиксировано |
| D2 | Ядро и CLI — Go | зафиксировано |
| D3 | GUI — отдельный непривилегированный процесс на Go; Wails v3, Fyne — запасной вариант | зафиксировано |
| D4 | Никакого setuid. root только у `toralld` под systemd | зафиксировано |
| D5 | IPC: system D-Bus + polkit для активного пользователя; root-сокет как fallback | выполнено в M3 |
| D6 | Firewall — только nftables, одна таблица `inet torall` | зафиксировано |
| D7 | v1: своя unit `torall-tor.service`, пользователь `debian-tor`, данные `/var/lib/tor/<instance>`, конфиг `/etc/tor/<instance>/torrc` | скорректировано |
| D8 | Конфиг инстанса — `/etc/tor/<instance>/torrc` | скорректировано |
| D9 | Пользователь — существующий `debian-tor`; новый пользователь не создаётся | скорректировано |
| D10 | Режим отказа — fail-closed | зафиксировано |
| D11 | IPv6 блокируется только в nftables; sysctl в v1 не меняется | зафиксировано |
| D12 | UDP по умолчанию блокируется, кроме DNS и DHCP | зафиксировано |
| D13 | DNS в v1 — только `redirect` UDP/53 → `DNSPort`; resolved и resolv.conf не меняются | зафиксировано |
| D14 | Никакой телеметрии | зафиксировано |
| D15 | Никакого shell-интерполяции пользовательских строк | зафиксировано |
| D16 | v1 не делает постоянных изменений сети: reboot = полный откат | зафиксировано |
| D17 | Автозапуска нет по умолчанию; таблица nftables живёт только в ядре | скорректировано |
| D18 | Аварийный откат — `torall restore` и `scripts/emergency-restore.sh`, без демона | зафиксировано |
| D19 | `on` включается только после ручного теста в VM; на рабочей машине применяет пользователь | зафиксировано |
| D20 | Tor слушает ControlPort `127.0.0.1:9051` с cookie auth; SocksPort выключен | зафиксировано |
| D21 | nftables применяется **до** запуска Tor: с первой секунды fail-closed | зафиксировано |
| D22 | `OnFailure=` guard ждёт 30–35 с; защита снимается только если демон не поднялся | зафиксировано |
| D23 | В v1 допускается только `instance: "torall"`; unit и пути фиксированы | зафиксировано |
| D24 | Смена цепочки — только вручную (`newnym`), cooldown 10 с; авто-ротации нет | зафиксировано |
| D25 | Автозапуск — только opt-in, по умолчанию off; `.deb` не включает юниты | выполнено в M5 |
| D26 | Пакет `.deb` собирается через nfpm; сначала amd64, arm64 — после теста на ARM | зафиксировано |
| D27 | AppArmor для `toralld` — отдельный enforce-профиль; `nft`/`systemctl`/`tor` запускаются через `Ux` | зафиксировано |
| D28 | M4 без apt-репозитория: `.deb` как CI artifact, GitHub Release только по тегу `v*` | зафиксировано |
| D29 | `apt remove` чистит state и снимает правила; `apt purge` удаляет конфиг и Tor-данные | зафиксировано |
| D30 | `torall.service` без `NoNewPrivileges`; AppArmor `Ux` для helper-утилит требует этого | зафиксировано |
| D31 | `toralld` стартует по D-Bus activation при первом GUI/CLI-запросе; по умолчанию автозапуска при boot нет | зафиксировано |
| D32 | Закрытие GUI не меняет состояние щита; `ON` остаётся `ON` | зафиксировано |
| D33 | Boot autostart: opt-in unit + marker; firewall до `network-online`, auto-confirm после проверок, при ошибке откат | выполнено в M5 |
| D34 | GNOME: GUI по умолчанию без трея (только окно), close завершает GUI, щит не меняется; `TORALL_GUI_TRAY=1` — opt-in | выполнено в M5 |

Если агент хочет изменить любой пункт — сначала обновляет таблицу и журнал
решений, потом код.

### 2.1 Безопасность и откат

Главное требование пользователя: приложение не должно оставить систему без
сети. Поэтому v1 сознательно «тупой» в хорошем смысле:

- не пишет `/etc/resolv.conf`, `/etc/systemd/resolved.conf`, `/etc/sysctl.d/*`;
- по умолчанию не включает `torall` и `torall-tor` в автозапуск (только
  явный opt-in через GUI);
- не добавляет правила в чужие nft-таблицы;
- после перезагрузки всё возвращается само.

Откат, от простого к радикальному:

```bash
sudo torall restore
sudo systemctl stop torall
sudo nft delete table inet torall
sudo systemctl stop torall-tor
sudo ./scripts/emergency-restore.sh
sudo reboot
sudo apt remove torall
```

Правила для агентов:

- никогда не запускать `torall on` и не применять `nft -f` на машине
  пользователя без его явного разрешения;
- синтаксис nft проверять только в `unshare -rn` или в VM;
- `restore` должен работать даже при мёртвом демоне и без чтения состояния;
- любое новое постоянное изменение (DNS, sysctl, автозапуск) требует бэкапа,
  кода восстановления и отдельного пункта в этой таблице.


---

## 3. Проверенное окружение (Ubuntu 26.04)

Проверено на машине разработчика 2026-12-03:

- Ubuntu 26.04.1 LTS, tor 0.4.9.11, nftables 1.1.6, systemd-resolved активен.
- Tor установлен как шаблон `tor@.service`, а не один демон:
  - юнит: `/usr/lib/systemd/system/tor@.service`;
  - конфиг инстанса: `/etc/tor/instances/%i/torrc`;
  - defaults: `/usr/share/tor/tor-service-defaults-torrc-instances`;
  - для инстанса создаётся пользователь `_tor-%i`;
  - `DataDirectory /var/lib/tor-instances/%i`, `ControlSocket` в `/run/tor-instances/%i`.
- В системе есть пользователь `debian-tor`, но для своего инстанса он не нужен.
- AppArmor-профиль: `/etc/apparmor.d/system_tor`.
- `tor.service` — oneshot-«мастер» для группы инстансов, не демон.
- `DNSPort` слушает **только UDP** и обрабатывает **только A, AAAA, PTR**
  (см. `man tor`). Это ограничение важно для дизайна DNS.
- AppArmor-профиль `system_tor` разрешает `/var/lib/tor/**`, `/etc/tor/**`,
  `/run/tor/...`, но **не** `/var/lib/tor-instances` и не `/run/tor-instances`.
  Поэтому шаблон `tor@` для своего инстанса требует правки AppArmor, а v1
  использует свою unit и пути внутри разрешённого дерева.
- M3 проверен на хосте: system D-Bus `org.torall.Control1`, polkit-действие
  `org.torall.control`; `torall status`, `newnym`, `check`, `logs` работают
  без sudo.

Эти факты перепроверять при смене дистрибутива/версии Tor.

---

## 4. Архитектура

```
┌──────────────────────────────┐
│ torall-gui (Wails v3)        │──┐
├──────────────────────────────┤  │   D-Bus system bus
│ torall (CLI, без root)       │──┼──────────────┐
└──────────────────────────────┘  │              │
                                                 ▼
                                   ┌───────────────────────────┐
                                   │ toralld (root, systemd)   │
                                   │  state machine + reconcile│
                                   └─────┬──────────┬──────────┘
                                         │          │
                     ┌───────────────────┘          └──────────────┐
                     ▼                                             ▼
        ┌────────────────────────┐                    ┌─────────────────────┐
        │ torall-tor (debian-tor)│                    │ nftables inet torall│
        │ TransPort/DNSPort      │                    │ redirect + drop     │
        └────────────────────────┘                    └─────────────────────┘
                     │
                     ▼
        ┌────────────────────────┐
        │ systemd-resolved /     │
        │ /etc/resolv.conf       │
        └────────────────────────┘
```

### 4.1 Компоненты

- `toralld` — единственный процесс с root. Владеет состоянием, генерирует
  конфиги, применяет правила, проверяет результат, откатывается.
- `torall` — CLI: system D-Bus + polkit для обычного пользователя, root-only Unix-сокет как fallback.
- `torall-gui` — трей и окно, тонкий клиент D-Bus.
- `torall-tor.service` — наш Tor-инстанс под уже существующим `debian-tor`.
- `systemd-resolved` — **не трогаем**; nftables заворачивает UDP/53 в DNSPort.

### 4.2 Границы ответственности

- GUI/CLI **никогда** не трогают nftables, sysctl, torrc и DNS.
- Демон **никогда** не доверяет аргументам клиента: всё валидируется.
- Демон **никогда** не вызывает shell. Только `exec.Command` с фиксированными
  аргументами и файлами.
- Пользовательские строки (имена профилей и т.п.) не попадают в torrc/nft без
  строгой валидации (regex `^[a-z0-9][a-z0-9-]{0,31}$`).

### 4.3 Планируемая структура репозитория

```
TorAll/
  AGENTS.md
  README.md
  go.mod
  cmd/
    torall/            # CLI
    toralld/           # демон
    torall-gui/        # GUI (Wails v3, M5)
  internal/
    config/            # конфиг, дефолты, валидация
    torrc/             # генерация и проверка torrc
    firewall/          # генерация/применение/удаление nftables
    dns/               # v2: локальный резолвер (позже)
    sysctl/            # v2: IPv6 (позже)
    torctl/            # systemctl + ControlPort (bootstrap, статус)
    engine/            # state machine, reconciliation, rollback
    ipc/               # Unix-сокет (root fallback)
    dbusapi/           # system/session D-Bus + polkit
    checks/            # проверки утечек
    state/             # персистентное состояние и prev-state
    gui/               # headless-логика GUI (без Wails/GTK)
    boot/              # opt-in автозапуск: marker + systemctl enable
  packaging/
    nfpm.yaml          # .deb
    scripts/           # postinst/prerm/postrm
    systemd/
    dbus/
    polkit/
    apparmor/
    man/
  test/
    netns/             # интеграционные сценарии
    qemu/              # матрица VM
```

---

## 5. Технический дизайн v1

### 5.1 torrc инстанса (v1: только `torall`)

Используем свою unit `torall-tor.service`, которая запускает Tor от
пользователя `debian-tor`. Пути выбраны внутри того, что разрешает штатный
AppArmor-профиль `system_tor`: `/var/lib/tor/**` и `/etc/tor/**`.

```
# /etc/tor/<instance>/torrc
# generated by torall; do not edit
DataDirectory /var/lib/tor/<instance>
SocksPort 0
ControlPort 127.0.0.1:9051
CookieAuthentication 1
CookieAuthFile /var/lib/tor/<instance>/control.authcookie
CookieAuthFileGroupReadable 0
TransPort 127.0.0.1:9040
DNSPort 127.0.0.1:9053
AutomapHostsOnResolve 1
VirtualAddrNetworkIPv4 10.192.0.0/10
Log notice syslog
SyslogIdentityTag torall
```

Требования:

- порты 9040/9053/9051 проверяются на занятость до запуска;
- файл пишется атомарно (temp + rename, root:root 0644);
- каталог данных `/var/lib/tor/<instance>` — 0700, владелец `debian-tor`;
- перед запуском `tor --verify-config -f ...` от имени `debian-tor`
  (через `setpriv`, чтобы проверка совпадала с реальным пользователем);
- bootstrap ждём через ControlPort, `GETINFO status/bootstrap-phase`,
  таймаут и понятная ошибка.

Почему не шаблон `tor@`: его пути `/var/lib/tor-instances` и
`/run/tor-instances` не покрыты штатным AppArmor-профилем, а трогать AppArmor
ради v1 мы не хотим.

### 5.2 nftables (эскиз, не финал)

Одна таблица, один `nft -f` для включения и один для удаления.

```
table inet torall {
  chain out_nat {
    type nat hook output priority -100; policy accept;

    # числовой uid debian-tor, не имя
    meta skuid 112 return
    ip daddr 127.0.0.0/8 return
    ip6 daddr ::1 return

    # DNS раньше LAN-исключений
    meta nfproto ipv4 meta l4proto udp udp dport 53 redirect to :9053

    # только если AllowLAN
    # ip daddr { 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16,
    #            169.254.0.0/16, 100.64.0.0/10 } return
    # ip daddr 224.0.0.0/4 return

    meta nfproto ipv4 meta l4proto tcp redirect to :9040
  }

  chain out_filter {
    type filter hook output priority 0; policy accept;

    meta skuid 112 return
    ip daddr 127.0.0.0/8 return
    ip6 daddr ::1 return

    # только если AllowLAN
    # ip daddr { ... } return
    # ip daddr 224.0.0.0/4 return

    meta l4proto udp udp sport 68 udp dport 67 accept
    meta l4proto udp drop
    meta l4proto tcp drop
    meta l4proto != udp meta l4proto != tcp drop
    meta nfproto ipv6 drop
  }
}
```

Правила реализации:

- сгенерированный ruleset начинается с `destroy table inet torall` — это
  атомарная идемпотентная замена, повторное применение не падает;
- никогда не делать `nft flush ruleset`; только `delete table inet torall` или
  `flush table inet torall`;
- перед применением `nft -c -f <file>`;
- применять только при `--verify-config`/`nft -c` успехе;
- `meta skuid` генерировать числом (UID из `os/user`), а не именем;
- учёт Docker/libvirt/VPN — через явные исключения, не через «угадывание».

### 5.3 DNS: известное ограничение и план

`DNSPort` не умеет TCP и не умеет записи кроме A/AAAA/PTR.

v1 (максимально безопасно):

- **не меняем** `systemd-resolved`, `resolv.conf` и `resolved.conf`;
- в nftables заворачиваем `udp dport 53` в `DNSPort` до LAN-исключений;
- запросы приложения к stub `127.0.0.53` остаются локальными, а upstream-запрос
  resolved (UDP/53) попадает в Tor;
- TCP/53 уходит через `TransPort` (это не утечка, но обходит DNSPort);
- при выключении ничего восстанавливать не нужно — правил больше нет.

Почему так: любое изменение resolv.conf — постоянное и опасное. В v1 цена
ошибки должна быть нулевой, поэтому DNS-конфиг системы не трогаем.

Ограничения, которые нужно проверить на живой системе:

- резолв HTTPS/SVCB может не работать → браузеры обычно откатываются;
- большие ответы и TCP/53 → проверить, не ломается ли резолв;
- если ломается заметно — в v2 добавить локальный резолвер (A/AAAA → DNSPort,
  остальное → DoH через TransPort), с бэкапом и явным откатом.

### 5.4 IPv6

v1 не пишет sysctl и не меняет конфиг ядра. IPv6 закрывается правилом
`meta nfproto ipv6 drop`, loopback (`::1`) разрешён. Это снимается вместе с
таблицей и не переживает ребут.

Отдельный режим `disable_ipv6` через `/etc/sysctl.d/` — только после v1, с
сохранением фактических значений и кодом восстановления.

### 5.5 Состояния

```
OFF ──TurnOn──> ARMING ──ok──> PENDING_CONFIRM ──confirm──> ON
  │                │                    │
  │                └──fail──> ERROR      └──timeout/decline──> OFF
  │
  └──TurnOff──> OFF

ON ──tor dies / check fail──> DEGRADED  (трафик заблокирован)
DEGRADED ──tor recovered──> ON
DEGRADED ──TurnOff──> OFF
```

Инварианты:

- `ON` выставляется только после всех проверок и явного подтверждения;
- `PENDING_CONFIRM` уже защищает трафик (таблица и Tor подняты), но `ON`
  ещё не наступил; timeout/decline ведёт в `OFF`;
- `DEGRADED` никогда не снимает блокировку;
- `OFF` всегда удаляет таблицу и останавливает unit, даже если Tor уже мёртв;
- состояние и «предыдущее состояние» лежат на диске
  (`/var/lib/torall/state.json`, `prev.json`);
- reconciliation раз в 5 с сверяет факт (nft table, unit) с желаемым.

### 5.6 Порядок включения

1. Проверить окружение (root, tor, nft, systemd, пользователь `debian-tor`).
2. Подготовить `/etc/tor/<instance>` и `/var/lib/tor/<instance>`, права.
3. Сгенерировать torrc, `tor --verify-config` от имени `debian-tor`.
4. Проверить свободность портов 9040/9053/9051 (сейчас это делает
   `torall doctor`; демон полагается на ошибку запуска Tor и откат).
5. Сгенерировать nft с реальным UID `debian-tor`, `nft -c -f`.
6. Применить nft. С этой секунды трафик заблокирован (fail-closed).
7. Запустить `torall-tor.service`, дождаться 100% bootstrap (таймаут ~120 с).
8. Проверки: exit IP = Tor, DNS, IPv6, отсутствие «чужих» established-сокетов.
9. Перейти в `PENDING_CONFIRM`; пользователь подтверждает в течение 60 с,
   иначе автоматический откат.
10. Только после подтверждения — `ON`.

Выключение — обратный порядок: остановить unit, удалить таблицу. Каждый шаг
идемпотентен. Постоянных изменений нет, поэтому откат не может «застрять».

### 5.6.1 Текущая реализация (M2–M3)

Сделано на 2026-12-03:

- `toralld` — state machine, reconcile, confirm-timeout, recovery;
- `torall on/off/status/confirm/newnym` — через system D-Bus + polkit или
  root-only Unix-сокет (fallback);
- `torall check` — exit IP, DNS, IPv6, HTTP timings;
- `torall logs` — последние строки журнала;
- `torall plan/doctor/restore` — без демона;
- nftables apply/remove/present; Tor запускается только после блокировки;
- ControlPort-клиент: AUTHENTICATE + GETINFO bootstrap;
- проверки exit IP, DNS, IPv6;
- systemd units: `torall.service`, `torall-tor.service`,
  `torall-restore.service`; `OnFailure=` guard с ожиданием recovery;
- `--dry-run` и `make smoke` — полный цикл без root и без изменений;
- тесты: engine, ipc (SO_PEERCRED), state, torctl, checks, torrc, nft в netns;
- `newnym` — протокол проверен фейковым ControlPort-сервером и dry-run;
- D-Bus-сервис и клиент проверены на session bus (`make dbus-smoke`) и на
  system bus хоста: `torall status`, `newnym`, `check`, `logs` без sudo;
  polkit-обвязка (`pkcheck`) покрыта тестами;
- `--json` для всех команд управления и диагностики; stdout в этом режиме
  содержит только JSON;
- man-страница `packaging/man/torall.1` устанавливается через `install-dev.sh`;
- GitHub Actions: формат, vet, тесты, race detector, socket- и D-Bus-smoke;
- проверено: `make check`, `make smoke`, `make dbus-smoke`,
  `go test -race ./...`.

Не сделано на момент M3: arm64-пакет, полный VM-тест `.deb` с AppArmor,
мосты, профили. GUI сделан в M5. M3 установлен и проверен на хосте
пользователя 2026-12-03; `.deb` собран и проверен на install/remove в
контейнере Ubuntu 26.04 2026-12-04; на рабочей машине автором изменения не
применялись.

#### Проверено в KVM VM (Ubuntu 26.04.1, 2026-12-03)

- `torall on` → `on`, `protected: true`, `check.torproject.org` вернул
  `IsTor: true`;
- IPv6 снаружи недоступен, DNS резолвится через Tor;
- `systemctl stop torall-tor` → `degraded`, трафик заблокирован, SSH жив
  (в VM был `allow_lan: true`);
- `torall off` → прямой IP, `IsTor: false`, таблица удалена;
- `kill -9` демона → systemd перезапустил, состояние `on`, защита сохранилась;
  guard `torall-restore` не снял правила;
- сломанный бинарь демона (не может подняться) → guard через ~35 с снял
  защиту, сеть открылась (аварийный клапан);
- reboot → `torall`/`torall-tor` inactive, таблицы нет, интернет прямой;
- запуск демона после reboot → boot-id обнаружил новый boot, состояние
  сброшено в `off`, сеть осталась прямой;
- `torall restore` → чистое состояние.

### 5.6.2 Пакет `.deb` (M4)

- Сборка — nfpm, `make package`; сейчас только `amd64`.
- `postinst` создаёт каталоги, делает `daemon-reload`, reload D-Bus и
  загружает AppArmor-профиль; **не** включает и не запускает юниты.
- `/usr/share/dbus-1/system-services/org.torall.Control1.service` запускает
  `toralld` по первому запросу GUI/CLI. Это не автозапуск при boot.
- `prerm` на remove/purge останавливает `torall` и `torall-tor`, удаляет
  только таблицу `inet torall`, чистит state и снимает AppArmor-профиль.
- `postrm purge` удаляет `/etc/torall`, `/etc/tor/torall`, `/var/lib/torall`,
  `/var/lib/tor/torall`; `/etc/resolv.conf` и sysctl не трогаются.
- AppArmor: enforce-профиль `usr.bin.toralld`; `nft`, `systemctl`, `setpriv`
  и `tor` запускаются через `Ux`.
- CI собирает `.deb` в artifact на каждый push и проверяет layout +
  install/remove/purge; `on/off` покрывают `make smoke` и systemd-контейнер.
  GitHub Release — только по тегу `v*`.
- Проверено 2026-12-04 в systemd-контейнере Ubuntu 26.04: install, `torall on`,
  `apt remove` при включённом щите, `apt purge`; AppArmor enforce — без
  denials.

### 5.7 Защита от самоблокировки

- если `SSH_CONNECTION`/`SSH_TTY` видны, CLI отказывается включать без
  `--allow-remote`; по root-сокету демон повторно проверяет переданный флаг.
  D-Bus-путь защищён polkit: неактивная SSH-сессия получает отказ ещё до
  вызова `TurnOn`;
- после применения — `PENDING_CONFIRM` на 60 с, иначе автоматический откат;
- таймер и подтверждение видны в CLI (`torall status`, `torall confirm`);
- `OnFailure=torall-restore.service` запускает guard: он ждёт 30–35 с,
  проверяет, что демон отвечает, и снимает защиту только если тот не поднялся;
  одиночное падение не открывает трафик;
- D-Bus-мутации разрешены polkit-действием `org.torall.control`:
  `allow_active=yes`, `allow_inactive=no`; SSH-сессия неактивна и получает
  отказ, локальный пользователь — без пароля;
- `torall restore` работает без демона и без валидного конфига.

### 5.8 Проверки («Проверить защиту»)

Сейчас реализовано в `torall check` и в проверках после `on`:

- `https://check.torproject.org/api/ip` → `IsTor: true`;
- DNS-запрос через системный резолвер → отвечает;
- IPv6: попытка соединения наружу → недоступно;
- HTTP timings и exit IP для ручной диагностики.

Пока не реализовано (не выдавать за готовое в UI/README):

- UDP-проба: пробный пакет → нет ответа;
- `ss -tunp`: нет established-соединений с внешними адресами, кроме процессов
  Tor;
- nft: счётчики таблицы растут.

Проверки должны быть безопасными: не делать «контрольную утечку» спецом.

---

### 5.9 GUI (M5)

- `cmd/torall-gui` — Wails v3.1.0, build tag `gui`, статические ассеты
  встроены через `embed`; Node/Vite не обязательны.
- `internal/gui` — headless-сервис без Wails/GTK: D-Bus-клиент, проверки,
  настройки, тесты.
- Трей: статус, вкл/выкл, открыть, проверить, выход. Закрытие окна прячет
  его в трей, но только когда трей реально доступен. SNI `Id`/`Title`
  заполняются (`SetLabel("TorAll")`), чтобы AppIndicator-хосты не получали
  безымянный элемент.
- GNOME: GUI по умолчанию работает **только окном** и не создаёт трей.
  Причина: в GNOME Shell нет нативного трея, а Ubuntu 26.04 (GNOME 50)
  использует AppIndicator extension, который регистрирует элементы и затем
  теряет их (`ubuntu/gnome-shell-extension-appindicator#628`). Скрытие окна
  там оставило бы невидимый процесс. Закрытие окна завершает GUI, но не
  меняет щит. `TORALL_GUI_TRAY=1` принудительно включает трей, если у
  пользователя исправленный extension. Второй запуск использует
  single-instance и показывает уже открытое окно.
- Окно: большой тумблер, честные фазы, подтверждение, отчёт проверки,
  детали, настройки, «О защите», RU/EN.
- Закрытие окна GUI **не меняет состояние щита**: если было `ON`, Tor
  остаётся включённым. Это защита от случайного слёта с Tor; выключение —
  только явный `off`/тумблер.
- `allow_lan` пока read-only: GUI не может менять `/etc/torall/config.json`
  без root. Уведомления — in-app toast; системные уведомления позже.
- Защита от случайного включения:
  - перед `TurnOn` — отдельное модальное подтверждение с предупреждением;
  - трей не включает щит одним кликом: открывает окно с подтверждением;
  - демон всё равно держит `PENDING_CONFIRM` 60 с и откатывается сам;
  - при `arming`/`pending_confirm` в окне виден recovery-баннер с
    «Выключить сейчас»;
  - если нет StatusNotifierItem, закрытие окна завершает приложение, а не
    прячет его в невидимый процесс;
  - GUI не трогает KDE/Plasma-конфиги, nftables, DNS и sysctl.
- Пакет `torall-gui` собирается через nfpm, зависит от `torall`,
  `libgtk-4-1`, `libwebkitgtk-6.0-4`; ставит `.desktop` и иконку.
- Автозапуск при загрузке — отдельный переключатель, по умолчанию off.
  Включает `torall.service` и marker `/var/lib/torall/autostart`;
  `torall.service` стартует до `network-online.target`, применяет firewall,
  после проверок auto-confirm, при ошибке откат. Это не включается пакетом.
- Сборка: `make gui-build` (CGO, GTK4/WebKitGTK 6.0 dev), пакет —
  `make package-gui` или `make package-all`. Обычный `go build ./...`
  собирает stub без GTK.
- Не сделано: системные уведомления, редактирование AllowLAN, stock Kubuntu
  ISO, Plasma Wayland и HiDPI. GNOME покрыт только оконным режимом; трей
  зависит от исправности AppIndicator extension в дистрибутиве.

### 5.10 Tor Browser (M6, Q5)

Обычный Tor Browser запускает **свой Tor**. Если просто запустить его при
включённом прозрачном Tor, его собственный Tor пойдёт наружу через наш
TransPort — получится Tor over Tor или поломка. Просто «запустить вместе»
нельзя.

Варианты, которые надо сравнить в M6:

1. **Отдельный cgroup**: запускать Tor Browser в user-scope и добавлять
   временное исключение по cgroup в nftables; остальной трафик остаётся в
   прозрачном Tor. Самый аккуратный, но сложный.
2. **SocksPort нашего Tor**: включить локальный `SocksPort` и запускать
   Tor Browser с `TOR_SKIP_LAUNCH=1`/системным SOCKS. Проще для пользователя,
   но меняет D20 и добавляет локальную поверхность.
3. **Временное выключение щита** на время Tor Browser с явным предупреждением.
   Просто и безопасно для Tor Browser, но остальные приложения на это время
   идут напрямую.

Решение по варианту — после M5. В UI появится отдельная кнопка «Tor Browser»,
но не раньше, чем будет выбран безопасный способ.

## 6. План разработки

Каждый этап заканчивается работающим артефактом и обновлением этого файла.
Оценки — full-time, без GUI-полировки.

### M0. Каркас и документы (0.5–1 день)

- [x] AGENTS.md с решениями и планом
- [x] README.md с разделом «Откат» в начале
- [x] `go.mod` (модуль `torall`), `.gitignore`, `Makefile`
- [x] `make check`: `gofmt`, `go vet`, `go test ./...`
- [x] CI-workflow после появления remote (GitHub Actions)

**Готово, когда:** `go build ./...` и `go test ./...` проходят на чистой машине.

### M1. Чистые генераторы без root (3–5 дней)

- [x] `internal/torrc`: Render + Verify
- [x] `internal/firewall`: Render (AllowLAN on/off) + Check (`nft -c`)
- [x] `internal/config`: дефолты, загрузка/валидация JSON
- [x] `torall plan` — печатает torrc, nft, список шагов, ничего не применяет
- [x] `torall doctor` — проверяет окружение и объясняет, что не так
- [x] golden-тесты на оба рендерера
- [x] `torall restore` + `scripts/emergency-restore.sh` — аварийный откат

**Готово, когда:** `torall plan` на чистой Ubuntu выдаёт валидные файлы,
`nft -c -f` их принимает, тесты покрывают AllowLAN и IPv6-ветки.

Проверено 2026-12-03 на Ubuntu 26.04: `nft -c -f` выполняется в
`unshare -rn` (без root и без влияния на хост), `tor --verify-config`
принимает сгенерированный torrc.

### M2. Демон и применение (1–2 недели)

- [x] `toralld` + systemd units (hardening, `ProtectSystem`; `NoNewPrivileges=no` из-за AppArmor `Ux`, см. D30)
- [x] state machine + `state.json`/`prev.json`
- [x] apply/rollback nft (DNS и sysctl в v1 не меняются)
- [x] запуск/остановка `torall-tor`, bootstrap через ControlPort
- [x] fail-closed при падении Tor
- [x] reconciliation-цикл
- [x] self-lockout guard (SSH + confirm timeout)
- [x] `OnFailure=` аварийное восстановление при краш-лупе демона
- [x] ручной интеграционный прогон в VM (KVM, Ubuntu 26.04, 2026-12-03)
- [x] end-to-end dry-run (`make smoke`)

**Готово, когда:** в VM сценарии on/off/reboot/crash/suspend проходят,
утечек нет, после `kill -9 toralld` правила остаются и сеть не открывается.

### M3. CLI (3–5 дней)

- [x] базовые `on`, `off`, `status`, `confirm` через Unix-сокет (M2)
- [x] `torall newnym` — ручная смена цепочек через `SIGNAL NEWNYM`
- [x] D-Bus + polkit для непривилегированного GUI и CLI
- [x] команды `check` и `logs`
- [x] `--json` для `status` и `check`
- [x] `--json` для остальных команд
- [x] man-страница (`packaging/man/torall.1`)

**Готово, когда:** полный цикл управляется только CLI, без GUI.

### M4. Пакетирование (3–5 дней)

- [x] `.deb` через nfpm, зависимости: tor, nftables, polkitd, dbus, systemd, ca-certificates, apparmor
- [x] упаковать polkit/D-Bus policy в .deb
- [x] AppArmor-профиль для `toralld` (enforce); on/off проверен в systemd-контейнере, denials нет
- [x] корректный `postrm`: остановить unit, снять правила; DNS не трогали
- [x] `apt remove` очищает state, `apt purge` удаляет конфиг и Tor-данные
- [x] тест установки/удаления на Ubuntu 26.04 (systemd-контейнер): install, on, remove while on, purge
- [x] D-Bus activation: `torall status` поднимает `toralld` без sudo
- [x] Kubuntu-специфика (polkit-агент KDE, трей) проверена в M5 на рабочем KDE-десктопе
- [ ] arm64: пакет не собран и не протестирован; нужен ARM-тестер

**Готово, когда:** `apt install ./torall.deb`, `torall on`, `apt remove torall`
не оставляют мусора и не ломают сеть.

Проверено 2026-12-04 в systemd-контейнере Ubuntu 26.04 (privileged,
отдельный netns, не рабочая машина): `.deb` ставится через apt; `torall on`
работает (HTTP 200 через Tor, `IsTor: true`, IPv6 blocked); `apt remove` при
включённом щите снимает таблицу, останавливает юниты и возвращает прямой
сеть; `apt purge` удаляет конфиг и Tor-данные. AppArmor enforce-профиль
загружен в AppArmor-namespace: `on/off` без denials; `pkcheck` для
`org.torall.control` на активной сессии возвращает 0. Kubuntu-специфика
(polkit-агент KDE, трей) — в M5; осталось: arm64.

### M5. GUI (1–2 недели)

- [x] каркас `cmd/torall-gui` на Wails v3.1.0, build tag `gui`
- [x] трей (StatusNotifierItem) и меню: вкл/выкл, статус, открыть, проверить, выйти
- [x] окно: большой тумблер, статус, «Проверить защиту», детали
- [x] настройки v1: AllowLAN (read-only), уведомления, «О защите»
- [x] обработка ошибок и DEGRADED без паники
- [x] локализация RU/EN, базовая тема и иконка трея
- [x] защита от случайного включения: модальное подтверждение, трей не включает напрямую, recovery-баннер, «Выключить сейчас»
- [x] пакет `torall-gui` в .deb
- [x] автозапуск: отдельный opt-in переключатель, default off; firewall до `network-online`, auto-confirm после проверок, проверено в systemd-контейнере
- [ ] отдельный режим IPv6 — после v1, с бэкапом и откатом
- [x] тест GUI/трея на рабочем KDE: Ubuntu 26.04 + kubuntu-desktop, Plasma 6.6.7, X11
- [x] GNOME: оконный режим без невидимого трея, single-instance, `TORALL_GUI_TRAY`
- [ ] stock Kubuntu ISO и Plasma Wayland: трей, HiDPI, шрифты
- [ ] stock Ubuntu GNOME/Wayland: окно, закрытие, polkit (трей — после фикса AppIndicator)

**Готово, когда:** пользователь без терминала включает/выключает щит и видит
честный статус; при падении Tor видит «заблокировано», а не «всё ок».

### M6. После v1 (не раньше)

- [ ] профили и группы (UID/GID/cgroup → разные TransPort)
- [ ] несколько инстансов Tor
- [ ] режим «только это приложение» (netns/uid)
- [ ] кнопка/режим запуска Tor Browser (см. §5.10)
- [ ] мосты/obfs4 в UI
- [ ] локальный DNS-резолвер (см. §5.3)
- [ ] автоподбор и ротация

---

## 7. Тестирование

### 7.1 Юнит

- рендереры torrc/nft — golden-файлы;
- валидация конфига и имён;
- state machine: таблица переходов, запрещённые переходы;
- парсинг bootstrap/ControlPort ответов;
- D-Bus-сервис/клиент на session bus и обвязка `pkcheck`.

### 7.2 Интеграция

Только в VM или netns, **не на рабочей машине**:

- on → проверки → off → состояние восстановлено;
- Tor убит → DEGRADED, трафик заблокирован;
- демон убит → правила на месте, recovery при старте;
- reboot → OFF по умолчанию (если не включён auto-on);
- suspend/resume, смена Wi-Fi/Ethernet, VPN;
- Docker/libvirt present;
- SSH-сессия: нет локаута;
- D-Bus/polkit: активный пользователь разрешён, SSH/неактивная сессия — нет;
- `torall check` и `torall logs` без root;
- IPv6 on/off;
- resolved stub on/off.

### 7.3 Матрица

- Ubuntu 26.04 и Kubuntu 26.04 (минимально);
- IPv6 enabled/disabled;
- resolved / plain resolv.conf;
- LAN bypass on/off.

---

## 8. Правила для агентов

### Можно

- читать код и системные конфиги;
- писать код, тесты, документацию;
- запускать `go build`, `go test`, `gofmt`, `go vet`;
- запускать `tor --verify-config` и `nft -c -f` на сгенерированных файлах.

### Нельзя без явного разрешения пользователя

- запускать `torall on` / `off` на его рабочей машине;
- применять nftables (`nft -f`) вне тестовой VM;
- менять `/etc/tor/torrc`, `/etc/resolv.conf`, sysctl, systemd-юниты;
- удалять/флашить чужие nft-таблицы;
- отключать AppArmor;
- добавлять телеметрию, сетевые вызовы «домой», аналитику.

### Обязательно

- `gofmt` и `go vet` перед коммитом;
- ошибки оборачивать (`%w`) и не терять контекст;
- все внешние команды — через `exec.CommandContext`, без `sh -c`;
- все временные файлы — `0600`, атомарная запись;
- любое изменение поведения — тест;
- при смене решения — обновить §2 и §11;
- коммиты оформлять по §13 (Angular/Conventional Commits, английский, imperative).

### Стиль

- пакеты маленькие, зависимости от stdlib в приоритете;
- интерфейсы — на стороне потребителя;
- никаких глобальных синглтонов, кроме `main`;
- логи структурированные (slog), без секретов и путей пользователя;
- комментарии по делу, на русском или английском, но единообразно в файле.

---

## 9. Команды

Go в системе не установлен; локальная копия лежит в
`/tmp/opencode/go-toolchain` и может не пережить перезагрузку. Установка без
root:

```bash
mkdir -p /tmp/opencode/go-toolchain
curl -L https://go.dev/dl/go1.27.4.linux-amd64.tar.gz \
  | tar -xz --strip-components=1 -C /tmp/opencode/go-toolchain
export PATH=/tmp/opencode/go-toolchain/bin:$PATH
```

(Версию брать актуальную с https://go.dev/dl/. Для сборки .deb нужен root или
CI.)

```bash
make check         # gofmt + vet + test
go test -race ./...
make build         # bin/torall, bin/toralld
make smoke         # end-to-end dry-run через Unix-сокет
make dbus-smoke    # end-to-end dry-run через session D-Bus
make package       # dist/torall_<version>_<arch>.deb
make package-check # dpkg-deb --info/--contents
```

Для `.deb` нужен nfpm:

```bash
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.0
export PATH="$(go env GOPATH)/bin:$PATH"
```

Эти же проверки выполняет GitHub Actions (`.github/workflows/ci.yml`) на
каждый push в `main` и на pull request; `.deb` уходит в artifact, Release —
только по тегу `v*`.

Установка dev-сборки (VM; на рабочей машине — осознанно, с готовым откатом):

```bash
sudo ./packaging/install-dev.sh
sudo systemctl start torall
torall doctor
torall status   # system D-Bus + polkit, без sudo
torall check
man torall
```

Проверка сгенерированного nft-файла (без применения):

```bash
torall plan --out /tmp/torall-plan
unshare -rn nft -c -f - < /tmp/torall-plan/torall.nft
```

---

## 10. Открытые вопросы

| # | Вопрос | Когда решить |
|---|--------|--------------|
| Q1 | Fyne или Wails окончательно | решено: Wails v3 (Fyne — запасной вариант) |
| Q2 | Лицензия: GPL-3.0 или MIT | решено: GPL-3.0-or-later |
| Q3 | Автовключение при загрузке: по умолчанию off или on | решено: opt-in, по умолчанию off (D25) |
| Q4 | AllowLAN по умолчанию | решено: false (безопаснее) |
| Q5 | Нужен ли режим «Tor Browser» отдельно от щита | решено: нужен отдельный режим/кнопка; дизайн — после M5 |
| Q6 | Стратегия DNS v2: локальный резолвер или DoH | после M4 |
| Q7 | Поддержка мостов/obfs4 в v1.1 | после M4 |

---

## 11. Журнал решений

| Дата | Решение | Причина |
|------|---------|---------|
| 2026-12-03 | v1 = весь трафик, один Tor | быстрее получить надёжную вещь |
| 2026-12-03 | Go для ядра и CLI | системные библиотеки, один бинарник, скорость разработки |
| 2026-12-03 | GUI отдельным процессом | привилегии не текут в UI, GUI можно заменить |
| 2026-12-03 | nftables, а не iptables | современный стек, атомарные ruleset |
| 2026-12-03 | штатный `tor@` + инстансы | не переизобретаем упаковку Ubuntu и AppArmor |
| 2026-12-03 | fail-closed | ошибка не должна открывать трафик |
| 2026-12-03 | v1 не меняет DNS и sysctl | откат должен быть нулевой ценой; ребут всё возвращает |
| 2026-12-03 | нет автозапуска в v1 | после сбоя система не останется без сети |
| 2026-12-03 | `restore` без демона | аварийный путь не должен зависеть от сломанного сервиса |
| 2026-12-03 | nft проверяется в `unshare -rn` | безопасно для хоста, работает без root |
| 2026-12-03 | своя unit вместо `tor@` | пути `tor@` вне штатного AppArmor; не трогаем AppArmor |
| 2026-12-03 | `debian-tor` вместо нового пользователя | пакет tor уже создаёт его; меньше системных изменений |
| 2026-12-03 | nft применяется до старта Tor | сеть не бывает открытой во время включения |
| 2026-12-03 | M2 IPC — root-only Unix-сокет | D-Bus/polkit отложены до M3, меньше поверхности |
| 2026-12-03 | `OnFailure` guard ждёт recovery | одиночный kill не должен открывать трафик; crash-loop — не должен блокировать навсегда |
| 2026-12-03 | v1: только instance `torall` | unit и AppArmor-пути фиксированы; профили позже |
| 2026-12-03 | M2 проверен в KVM VM | on/off, fail-closed, kill -9, guard, reboot |
| 2026-12-03 | boot-id сбрасывает состояние после reboot | runtime-правила не переживают ребут; не блокируем сеть при старте демона |
| 2026-12-03 | `newnym` только вручную, cooldown 10 с | авто-ротация рвёт соединения и не создаёт новую личность |
| 2026-12-03 | D-Bus + polkit для управления | GUI/CLI без sudo; root-сокет остаётся fallback |
| 2026-12-03 | M3 проверен на хосте | `status/newnym/check/logs` без sudo через system bus |
| 2026-12-03 | AllowLAN=false зафиксирован | Q4 закрыт: безопаснее по умолчанию |
| 2026-12-03 | `torall check` — клиентская диагностика | проверяет реальный путь пользователя и работает без root |
| 2026-12-03 | приняты Angular/Conventional Commits | единый читаемый формат истории и ревью |
| 2026-12-04 | `--json`: stdout только JSON | пригодно для скриптов и GUI; человеческий текст не смешивается с данными |
| 2026-12-04 | CI на GitHub Actions | remote появился; формат, vet, тесты, race, smoke проверяются автоматически |
| 2026-12-04 | IPC-клиент читает ответ при ошибке записи | сервер вправе отказать до чтения запроса; клиент должен показать причину, а не `broken pipe` |
| 2026-12-04 | Q3 закрыт: автозапуск opt-in, default off | captive portal и fail-closed делают auto-on по умолчанию опасным; `.deb` не включает юниты |
| 2026-12-04 | Q1 закрыт: GUI на Wails v3 | гибкий UI и нативный трей с v3.0; Fyne — fallback, если спайк выявит проблемы с Wayland или зависимостями |
| 2026-12-04 | Q2 закрыт: GPL-3.0-or-later | копилефт держит производные аудируемыми; текущие зависимости совместимы |
| 2026-12-04 | M4: nfpm, amd64-first | меньше boilerplate, чем debian/; arm64 без тестера не выпускаем |
| 2026-12-04 | M4: AppArmor-профиль для toralld | helpers через Ux; toralld остаётся в клетке, полный тест в VM |
| 2026-12-04 | M4: без apt-репозитория | `.deb` как artifact; Release только по тегу, без спама на каждый push |
| 2026-12-04 | apt remove чистит state | иначе reinstall может восстановить старое «on» и неожиданно включить firewall |
| 2026-12-04 | Kubuntu-специфика перенесена в M5 | M4-пакет не содержит GUI; KDE-слой — polkit-агент и трей — проверяется вместе с GUI |
| 2026-12-04 | M5: Wails v3.1, статические assets | не тащим Node/Vite в сборку; `internal/gui` тестируется без GTK |
| 2026-12-04 | GUI: защита от случайного включения | модальное подтверждение, трей не включает напрямую, recovery-баннер и откат через демон |
| 2026-12-04 | GUI: отдельный пакет `torall-gui` | GTK/WebKit не нужны headless-системам; `torall` остаётся базовым пакетом |
| 2026-12-04 | `NoNewPrivileges=no` для torall | AppArmor `Ux` для nft/systemctl/pkcheck/tor иначе получает `operation not permitted`; остальной systemd-hardening и профиль toralld сохранены |
| 2026-12-04 | D-Bus activation для toralld | новый пользователь запускает GUI/CLI без sudo и без ручного `systemctl start`; это не автозапуск при boot |
| 2026-12-04 | GUI/трей проверены на рабочем KDE | Ubuntu 26.04 + kubuntu-desktop, Plasma 6.6.7, X11; stock Kubuntu/Wayland — отдельно |
| 2026-12-04 | Закрытие GUI не меняет щит | защита от случайного слёта с Tor; OFF только явной командой |
| 2026-12-04 | Q5: Tor Browser — отдельный режим | свой Tor у Tor Browser конфликтует с прозрачным; вариант cgroup/SocksPort/off решается в M6 |
| 2026-12-04 | Автозапуск щита при boot | opt-in переключатель; unit до network-online, auto-confirm; проверено в systemd-контейнере: после restart on, IsTor true |
| 2026-12-05 | GNOME: GUI только окном, без трея | в GNOME нет нативного трея, а AppIndicator extension в Ubuntu 26.04 теряет элементы; скрытие окна оставляло невидимый процесс. `TORALL_GUI_TRAY=1` — opt-in |
| 2026-12-05 | GUI single-instance + SNI label | повторный запуск показывает скрытое окно; `SetLabel("TorAll")` не даёт AppIndicator-хостам безымянный `Id` |

---

## 12. Критерии готовности v1

- [x] включается и выключается одной командой из CLI;
- [x] включается и выключается одной кнопкой из GUI;
- [x] статус честный: ON только после проверок;
- [x] при падении Tor трафик блокируется, статус DEGRADED;
- [x] DNS, IPv6, UDP закрыты и проверены;
- [x] выключение полностью восстанавливает систему;
- [x] после reboot — предсказуемое состояние;
- [x] `.deb` ставится/удаляется чисто на Ubuntu 26.04 (systemd-контейнер: on/off/remove/purge); KDE/Plasma проверен на рабочем десктопе X11; stock Kubuntu/Wayland и GNOME/Wayland — TODO (GNOME работает в оконном режиме без трея);
- [x] документация с ограничениями доступна из UI (раздел «О защите»);
- [x] интеграционные тесты зелёные в VM.

---

## 13. Правила коммитов

Источники:

- [Angular Git Commit Message Convention](https://github.com/angular/angular/blob/main/CONTRIBUTING.md#-commit-message-format)
- [conventionalcommits.org](https://www.conventionalcommits.org/ru/v1.0.0-beta.4/)
- [gist «Оформление коммитов»](https://gist.github.com/DmitriiNazimov/f9cf7d0631d12c19827518b8bd8134c4)

Ниже — подробная выжимка из этих источников, адаптированная под TorAll.
Сообщения коммитов пишутся **на английском**, даже если документация на
русском.

### 13.1 Шаблон

```text
<type>(<scope>): <description>

<body>

<footer>
```

`type`, `scope` и `description` вместе образуют заголовок (header).

- **type** — тип изменения: `feat`, `fix`, `refactor`, `chore`, `test`,
  `style`, `docs` (и опционально `perf`, `build`, `ci`).
- **scope** — область: пакет, директория или часть проекта. Не обязателен,
  но желателен. Пишется строчными буквами.
- **description** — суть изменения, начиная с глагола в повелительном
  наклонении: `add`, `update`, `improve`, `remove`, `fix`, `split`.
- **blank line** — пустая строка между заголовком и телом, а также между
  телом и футером.
- **body** — зачем и почему сделано именно так; какие последствия и
  альтернативы. Не пересказ диффа.
- **footer** — критические изменения, задачи, issues.

Пример:

```text
feat(engine): block traffic before starting tor

Apply the nftables ruleset before the unit starts so a failed
bootstrap cannot leak traffic. Roll back both on error.

Closes #12
```

### 13.2 Заголовок

Правила:

1. Язык — английский.
2. Заголовок начинается с маленькой буквы.
3. Точка в конце не ставится.
4. Длина — до 100 символов, лучше до 50. Подробности — в теле.
5. Description начинается с глагола в настоящем времени:
   `add`, `update`, `improve`, `remove`, а не `added`, `updates`,
   `fixing`.
6. `type` и `scope` — строчными.
7. Не использовать `WIP`, `fix`, `changes`, `stuff`, `misc` без смысла.

Плохо:

```text
Changed render method in Block
```

Лучше:

```text
refactor: update render method
```

Хорошо:

```text
refactor(firewall): split renderer and nft client
```

### 13.3 Тело

Тело отвечает на вопросы:

- **зачем** это изменение;
- **почему** выбрано такое решение;
- какие есть последствия, ограничения, альтернативы;
- на что обратить внимание при ревью.

Правила:

- отделяется от заголовка пустой строкой;
- переносится примерно по 72 символам;
- не пересказывает построчно дифф;
- может содержать списки, ссылки на issues и измерения.

### 13.4 Футер

Футер отделяется пустой строкой и может содержать:

- `BREAKING CHANGE: ...` — критические изменения;
- `Closes #123` / `Fixes #123` — закрывает issue;
- `Refs: #123, #456` — связанные задачи;
- другие ссылки (PR, тикеты, документация).

`BREAKING CHANGE:` пишется заглавными, затем краткое описание, пустая
строка и подробности. Может быть у коммита любого типа.

Пример:

```text
feat(config): require control_port

Stop guessing the Tor control port.

BREAKING CHANGE: config files without control_port are rejected
```

### 13.5 Типы коммитов

Основные:

| type | Когда использовать |
|------|--------------------|
| `feat` | новая функциональность |
| `fix` | исправление бага |
| `refactor` | изменение кода без новой функциональности и без исправления бага |
| `chore` | конфиги, сборка, зависимости, служебные файлы |
| `test` | только тесты |
| `style` | форматирование, опечатки, отступы без изменения смысла |
| `docs` | только документация |

Дополнительные (использовать по необходимости):

| type | Когда использовать |
|------|--------------------|
| `perf` | оптимизация производительности |
| `build` | система сборки и внешние зависимости |
| `ci` | конфигурация CI |

`refactor` — самый частый тип. Если изменение меняет поведение — это уже
`feat` или `fix`, а не `refactor`.

### 13.6 Scope для TorAll

Желательные scope:

`engine`, `torctl`, `firewall`, `ipc`, `config`, `torrc`, `state`,
`checks`, `dryrun`, `cli`, `daemon`, `packaging`, `docs`, `scripts`,
`build`.

Примеры:

```text
feat(engine): add confirm timeout and rollback
fix(torctl): handle control port errors
test(ipc): cover peer uid checks
chore(build): add CGO-free build target
docs(readme): add emergency rollback
feat(packaging): add systemd units
```

### 13.7 Merge Pull Request

Если коммит — merge PR:

1. Заголовок формируется по тем же правилам.
2. В конец заголовка добавляется номер PR в скобках:
   `refactor(Block.ts): update render method (#67)`.
3. Сообщения коммитов из сливаемой ветки перечисляются в теле.

Пример:

```text
docs(readme): add emergency rollback (#3)

* docs(workflow): fix branch name
* chore(build): add commitlint to devDependencies

Some extra notes.
```

### 13.8 Гигиена перед коммитом

Перед коммитом:

```bash
gofmt -l .
go vet ./...
go test ./...
make check
make dbus-smoke   # если менялся D-Bus/polkit
git diff --check
git status
```

Правила:

- один коммит — одна логическая причина изменения;
- код и тесты — рядом, если тесты небольшие; большой блок тестов можно
  вынести в отдельный `test:`-коммит;
- документацию и упаковку лучше не смешивать с логикой;
- не коммитить `bin/`, временные файлы, секреты, состояние и `/tmp`-пути;
- не коммитить сломанную сборку;
- перед push просмотреть историю: не должно быть `WIP`, `fixup`, `oops`.

Если история грязная, использовать `git rebase -i`:

- можно переставить, объединить, переименовать коммиты;
- **нельзя** делать rebase в публичных (уже запушенных) ветках;
- rebase — только в локальной ветке разработки.

### 13.9 Чек-лист коммита

- [ ] выбран правильный `type`;
- [ ] `scope` понятен (если нужен);
- [ ] description с маленькой буквы, без точки, с глаголом;
- [ ] заголовок до 100 символов, лучше до 50;
- [ ] есть пустая строка перед телом и футером;
- [ ] тело объясняет «зачем/почему», а не пересказывает дифф;
- [ ] `BREAKING CHANGE` и issues — в футере;
- [ ] `make check` зелёный;
- [ ] при изменениях D-Bus — `make dbus-smoke` зелёный;
- [ ] в коммит не попали `bin/`, секреты и временные файлы;
- [ ] сообщение на английском.
