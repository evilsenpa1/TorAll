# TorAll

[Русский](README.md) | [English](README.en.md) | [中文](README.zh-CN.md)

Один переключатель: включить или выключить прозрачный Tor для всего трафика
Ubuntu/Kubuntu. Без консолей, torrc и nftables для конечного пользователя.

**Текущий статус: M3/M4 закрыты, M5 в работе.** Прозрачный Tor, CLI и
привилегированный демон: `on`, `off`, `status`, `confirm`, `newnym`, `check`,
`logs`, аварийный `restore`; `--json`, man-страница и CI. Управление — через
system D-Bus + polkit без sudo; root-сокет остаётся fallback. `.deb` (M4,
amd64) проверен в systemd-контейнере Ubuntu 26.04. GUI на Wails v3 собирается
в отдельный `.deb`: трей, окно, проверка, настройки и защита от случайного
включения. GUI и трей проверены на рабочем KDE (Ubuntu 26.04 +
kubuntu-desktop, Plasma 6.6.7, X11); opt-in автозапуск проверен в
systemd-контейнере. На GNOME GUI сознательно работает в оконном режиме без
трея (см. «GNOME» ниже). Осталось: stock Kubuntu/Plasma Wayland и HiDPI,
системные уведомления, режим Tor Browser и arm64.

Применение меняет реальные правила nftables. Перед включением прочитайте
раздел «Откат».

---

## ⚠️ Если сеть сломалась — откат

### 1. Штатный откат

```bash
sudo torall restore
```

Он делает четыре вещи:

1. останавливает `torall.service`, чтобы демон не вернул правила обратно;
2. удаляет таблицу `inet torall`;
3. останавливает `torall-tor.service`;
4. очищает `/var/lib/torall/state.json` и `prev.json`.

### 2. Если бинарника нет или он сломан

```bash
sudo systemctl stop torall
sudo nft delete table inet torall
sudo systemctl stop torall-tor
```

### 3. Скрипт

```bash
sudo ./scripts/emergency-restore.sh
# или, после install-dev.sh:
sudo /usr/share/doc/torall/emergency-restore.sh
```

### 4. Если не работает графика

`Ctrl+Alt+F3`, войдите и выполните команды из пункта 2. Вернуться:
`Ctrl+Alt+F2` (или F1/F7).

### 5. Перезагрузка

```bash
sudo reboot
```

Правила nftables живут только в ядре и не переживают ребут. По умолчанию
`torall-tor` и `torall` не включены в автозапуск. `/etc/resolv.conf` и sysctl
приложение не меняет.

После ребута сеть прямая. Если вручную запустить демон, он увидит новый
`boot_id`, сбросит старое состояние в `off` и **не** заблокирует сеть.

Если пользователь включил отдельный переключатель «Автозапуск при загрузке»,
система стартует иначе: `torall.service` запускается до
`network-online.target`, применяет firewall, поднимает Tor, делает проверки и
только после этого переходит в `ON`. Остальные приложения в это время уже
блокированы. При ошибке Tor/проверок щит откатывается и сеть открывается.

### 6. Полное удаление dev-установки

```bash
sudo torall restore
sudo systemctl disable --now torall torall-tor 2>/dev/null || true
sudo rm -f /etc/systemd/system/torall*.service
sudo rm -f /usr/bin/torall /usr/bin/toralld
sudo rm -f /etc/dbus-1/system.d/org.torall.conf
sudo rm -f /usr/share/dbus-1/system-services/org.torall.Control1.service
sudo rm -f /usr/share/polkit-1/actions/org.torall.policy
sudo rm -f /usr/share/man/man1/torall.1
sudo apparmor_parser -R /etc/apparmor.d/usr.bin.toralld 2>/dev/null || true
sudo rm -f /etc/apparmor.d/usr.bin.toralld
sudo rm -rf /etc/torall /etc/tor/torall /var/lib/tor/torall /var/lib/torall
sudo rm -rf /usr/lib/torall /usr/share/doc/torall
sudo systemctl daemon-reload
sudo systemctl reload dbus 2>/dev/null || true
```

### Что приложение меняет на диске

| Путь | Что это | Мешает сети? |
|------|---------|--------------|
| `/etc/tor/torall/torrc` | конфиг Tor | нет, пока unit не запущен |
| `/var/lib/tor/torall/` | DataDirectory Tor | нет |
| `/etc/torall/config.json` | настройки | нет |
| `/var/lib/torall/state.json`, `prev.json` | состояние демона | нет |
| `torall-tor.service` | unit Tor | запускается только демоном |
| `torall.service` | unit демона | не включён по умолчанию; opt-in автозапуск |
| `/var/lib/torall/autostart` | marker opt-in автозапуска | нет |
| `/etc/systemd/system/multi-user.target.wants/torall.service` | enable-ссылка, только если включён автозапуск | нет |
| `/usr/lib/torall/on-failure.sh` | OnFailure guard | нет |
| `/etc/dbus-1/system.d/org.torall.conf` | D-Bus policy | нет |
| `/usr/share/dbus-1/system-services/org.torall.Control1.service` | запуск демона по запросу | нет |
| `/usr/share/polkit-1/actions/org.torall.policy` | polkit-действие | нет |
| `/etc/apparmor.d/usr.bin.toralld` | AppArmor-профиль демона | нет |
| таблица `inet torall` | правила nftables в ядре | да, удаляется одной командой |

В v1 **не трогаются**: `/etc/tor/torrc`, `/etc/resolv.conf`,
`/etc/systemd/resolved.conf`, `/etc/sysctl.d/*`. Автозапуск systemd
по умолчанию не меняется; только явный opt-in переключатель в GUI.

---

## Как это работает

```
torall (CLI) ── D-Bus + polkit (обычный пользователь) ──┐
              └─ Unix socket 0600, uid 0 (root) ────────┤
                                                       ▼
                                              toralld (root, systemd)
                                              │
                          ┌───────────────────┼───────────────────┐
                          ▼                   ▼                   ▼
                  torall-tor.service    nftables inet torall   checks
                  (debian-tor)          (redirect + drop)      (exit IP,
                          │                                     DNS, IPv6)
                          ▼
                  ControlPort 127.0.0.1:9051
```

### Порядок включения

1. Подготовить `/etc/tor/torall` и `/var/lib/tor/torall` (владелец `debian-tor`).
2. Сгенерировать torrc и проверить `tor --verify-config` от имени `debian-tor`.
3. Сгенерировать nftables с **реальным** UID `debian-tor` и применить его.
   С этой секунды трафик заблокирован — fail-closed.
4. Запустить `torall-tor.service` и дождаться bootstrap 100%.
5. Проверить exit IP через `check.torproject.org`, DNS и IPv6. Если проверка
   недоступна, включение откатывается: «не смогли подтвердить» лучше, чем
   «надеемся, что работает».
6. Перейти в `PENDING_CONFIRM`. Пользователь подтверждает в течение 60 секунд,
   иначе автоматический откат.
7. Только после подтверждения — `ON`.

Если любой шаг падает, демон останавливает Tor и снимает правила. Сеть
возвращается. Если Tor умер уже после включения — правила остаются, трафик
блокируется, состояние `DEGRADED`.

Поле `protected` в статусе означает «нет прямых утечек»: таблица правил
загружена. Оно не означает, что Tor доступен — для этого смотрите
`tor active`. Во время `PENDING_CONFIRM` защита уже действует, но её ещё
нужно подтвердить.

### Защита от самоблокировки

- `torall on` отказывается работать при видимой SSH-сессии без
  `--allow-remote`.
- 60-секундное подтверждение: не подтвердили — откат.
- Если демон падает, systemd сначала пытается перезапустить его. Guard
  `torall-restore.service` ждёт 30–35 секунд и проверяет, что демон реально
  отвечает. Если поднялся — защита остаётся. Если нет — снимает правила,
  чтобы не оставить пользователя без сети. Это сознательный компромисс:
  одиночное падение не открывает трафик, затяжной crash-loop — открывает.
- `torall restore` не зависит от демона и от валидного конфига; если демон
  не остановился штатно, restore отправляет ему SIGKILL.

---

## Команды

```bash
# Показать, что будет сделано. Ничего не применяет.
torall plan
torall plan --out /tmp/torall-plan
torall plan --json

# Проверить окружение (можно без root)
torall doctor
torall doctor --json

# Включить. На активном десктопе — без sudo, через D-Bus/polkit.
torall on
torall on --yes          # без интерактивного подтверждения
torall on --json --yes   # машинный вывод, без вопросов
torall on --allow-remote # осознанно, по SSH (обычно нужен sudo)

# Статус
torall status
torall status --json

# Подтвердить, что оставляем включённым
torall confirm
torall confirm --json

# Попросить Tor построить новые цепочки для новых соединений
torall newnym
torall newnym --json

# Диагностика: exit IP, DNS, IPv6, HTTP-задержки
torall check
torall check --json
torall logs -n 50
torall logs --json

# Выключить
torall off
torall off --json

# Аварийно снять всё (нужен root)
sudo torall restore
sudo torall restore --dry-run --json
```

`on` возвращается сразу после старта операции и печатает финальный статус.
В интерактивном терминале он спросит `Keep it? [y/N]`. С `--json` вопрос не
задаётся: без `--yes` команда вернёт статус `pending_confirm`, и решение
принимается отдельным `torall confirm`.

В режиме `--json` в stdout попадает только один JSON-документ; служебные
сообщения и ошибки идут в stderr. Это удобно для скриптов и будущего GUI.

Установленная man-страница: `man torall`.

На активном локальном десктопе polkit разрешает управление без пароля
(`allow_active=yes`). По SSH сессия неактивна, поэтому D-Bus-вызов будет
отклонён; используйте локальную консоль или `sudo torall on --allow-remote`.
Root всегда может пользоваться Unix-сокетом: `sudo torall ...`.

Транспорт можно выбрать явно:

```bash
torall status --dbus=system   # system bus + polkit
sudo torall status --dbus=none   # только root-сокет (нужен root)
torall status --socket /tmp/torall.sock --dbus=none  # dry-run
```

### Смена цепочки

`torall newnym` отправляет Tor сигнал `SIGNAL NEWNYM`:

- новые соединения пойдут через новые цепочки;
- уже открытые вкладки/соединения останутся на старых цепочках, пока их не
  закрыть или не перезагрузить страницу;
- exit может остаться тем же — Tor не гарантирует другой выходной узел;
- Tor сам ограничивает частоту сигнала, поэтому в TorAll стоит cooldown
  10 секунд.

Это ручная операция. Автоматическая смена IP каждые несколько секунд вредна:
рвёт загрузки и логины, не гарантирует новый exit, увеличивает нагрузку и не
создаёт новую «личность» — cookies и fingerprint остаются те же.

---

## Установка из .deb (M4)

Пакет собирается через nfpm. Сейчас поддерживается только `amd64`:

```bash
# один раз: сам nfpm
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.0
export PATH="$(go env GOPATH)/bin:$PATH"

make package
make package-gui      # после make gui-build, если нужен GUI
ls dist/*.deb
sudo apt install ./dist/torall_0.2.0~dev0-1_amd64.deb \
                  ./dist/torall-gui_0.2.0~dev0-1_amd64.deb
```

`make package-all` собирает GUI-бинарник и оба `.deb` одной командой (нужны
GTK4/WebKitGTK dev-пакеты).

Версия по умолчанию — `0.2.0~dev0-1`. Для релизной сборки:
`make package VERSION=0.2.0-1`.

`apt install` сам подтянет зависимости: `tor`, `nftables`, `polkitd`, `dbus`,
`systemd`, `ca-certificates`, `apparmor`.

Пакет кладёт:

- `/usr/bin/torall`, `/usr/bin/toralld`
- `/usr/lib/systemd/system/torall*.service`
- `/etc/torall/config.json` (conffile)
- `/etc/dbus-1/system.d/org.torall.conf`
- `/usr/share/dbus-1/system-services/org.torall.Control1.service`
- `/usr/share/polkit-1/actions/org.torall.policy`
- `/usr/lib/torall/on-failure.sh`
- `/etc/apparmor.d/usr.bin.toralld`
- `/usr/share/man/man1/torall.1`
- `/usr/share/doc/torall/README.md`, `README.en.md`, `README.zh-CN.md`,
  `LICENSE`, `copyright`, `emergency-restore.sh`

`torall-gui` дополнительно кладёт:

- `/usr/bin/torall-gui`
- `/usr/share/applications/torall-gui.desktop`
- `/usr/share/icons/hicolor/scalable/apps/torall.svg`
- `/usr/share/man/man1/torall-gui.1`

Пакет **не** включает сервис при загрузке. Демон стартует по первому запросу
через D-Bus activation, поэтому ручной `systemctl start` не обязателен:

```bash
torall doctor
torall status        # первый запрос запускает toralld
torall-gui           # или из меню приложений
torall on
```

Если хочется запустить демон заранее:

```bash
sudo systemctl start torall
```

По умолчанию автозапуска при boot нет: после перезагрузки демон не работает,
пока его не попросит GUI/CLI. Его можно включить отдельным переключателем
«Автозапуск при загрузке»; он выключен по умолчанию.

Удаление:

- `sudo apt remove torall-gui` — только GUI, настройки в
  `~/.config/torall/gui.json` остаются.
- `sudo apt remove torall` — останавливает юниты, снимает таблицу `inet torall`,
  очищает state; conffile и Tor-данные остаются.
- `sudo apt purge torall-gui torall` — дополнительно удаляет `/etc/torall`,
  `/etc/tor/torall`, `/var/lib/torall`, `/var/lib/tor/torall`.

Если после установки `torall on` падает из-за AppArmor, временно отключите
профиль и сообщите об ошибке:

```bash
sudo apparmor_parser -R /etc/apparmor.d/usr.bin.toralld
```

### arm64

Пакет сейчас собирается только для `amd64`. `arm64` не собран и не
протестирован: нужен человек с ARM-машиной или ARM-VM. `make package
ARCH=arm64` на amd64-хосте намеренно отказывается собирать, чтобы не упаковать
чужие бинарники. После проверки на ARM добавим полноценную поддержку и
прогоним тот же чек-лист.

### GitHub Releases и CI

CI на каждый push собирает `.deb` и кладёт его в artifact (не в Releases)
вместе с `SHA256SUMS`. GitHub Release создаётся только по тегу `v*`, например
`v0.2.0-1`. Так `git push` в `main` не спамит релизами.

## Установка из исходников (dev)

```bash
make build
sudo systemctl stop torall 2>/dev/null || true
sudo ./packaging/install-dev.sh
sudo systemctl start torall
torall doctor
torall status        # без sudo для активного пользователя
torall on
```

`install-dev.sh` кладёт:

- `/usr/bin/torall`, `/usr/bin/toralld`
- `/etc/systemd/system/torall*.service`
- `/etc/torall/config.json` (если файла ещё нет)
- `/etc/tor/torall/`
- `/etc/dbus-1/system.d/org.torall.conf`
- `/usr/share/dbus-1/system-services/org.torall.Control1.service`
- `/usr/share/polkit-1/actions/org.torall.policy`
- `/usr/lib/torall/on-failure.sh`
- `/etc/apparmor.d/usr.bin.toralld`
- `/usr/share/man/man1/torall.1`

Он **не** запускает и **не** включает сервисы. Это делаете вы. Скрипт
перезагружает D-Bus-политику, если `dbus` активен, и загружает AppArmor-профиль.

## GUI (M5)

GUI — отдельный непривилегированный процесс на Wails v3.1.0. Он общается с
демоном только через system D-Bus.

Установка из `.deb`:

```bash
sudo apt install ./torall_0.2.0~dev0-1_amd64.deb ./torall-gui_0.2.0~dev0-1_amd64.deb
torall-gui
```

`torall-gui` зависит от `torall`, `libgtk-4-1` и `libwebkitgtk-6.0-4`.
Приложение появляется в меню KDE как `TorAll`.

Сборка:

```bash
sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev
make gui-build
make gui-run
# или сразу оба .deb:
make package-all
```

Что уже есть:

- трей: статус, включить/выключить, открыть, проверить, выход;
- окно: большой тумблер, честный статус, подтверждение, «Проверить защиту»,
  детали, настройки, «О защите»;
- RU/EN, тёмная тема, детект `degraded`;
- `allow_lan` показан read-only: менять `/etc/torall/config.json` может только
  root;
- отдельный переключатель «Автозапуск при загрузке», по умолчанию выключен;
- уведомления пока in-app toast, системные — позже.

### Защита от случайного включения

- Перед `включить` GUI показывает отдельное подтверждение с предупреждением.
- Трей не включает щит одним кликом: открывает окно с подтверждением.
- Демон держит `pending_confirm` 60 секунд; без подтверждения щит выключается
  сам.
- Если окно открылось при `arming`/`pending_confirm`, виден recovery-баннер с
  кнопкой «Выключить сейчас».
- **Закрытие окна не меняет состояние щита.** Если Tor был включён, он
  остаётся включённым. Это специально: случайно закрытая GUI не должна
  сбрасывать защиту. Выключение — только явный тумблер/`torall off`.
- Если трей недоступен (GNOME, либо в системе нет StatusNotifierItem),
  закрытие окна завершает приложение, а не оставляет невидимый процесс.
- GUI не меняет KDE/Plasma-конфиги, nftables, DNS и sysctl.
- Аварийный путь остаётся консольным: `sudo torall restore`.

### GNOME

В GNOME Shell нет собственного трея: иконки показывает расширение
AppIndicator/KStatusNotifierItem. В Ubuntu 26.04 (GNOME Shell 50) это
расширение сейчас нестабильно — элемент регистрируется и тут же пропадает
(`ubuntu/gnome-shell-extension-appindicator#628`), поэтому трей-иконки
пропадают у многих приложений.

Чтобы не оставить невидимый процесс, `torall-gui` на GNOME по умолчанию
работает **только окном**:

- трей не создаётся;
- закрытие окна завершает GUI (сам щит при этом не меняется: если был `ON`,
  он остаётся `ON`);
- повторный запуск из меню приложений снова открывает окно (single instance);
- `TORALL_GUI_TRAY=1 torall-gui` включает трей, если у вас исправленный
  AppIndicator extension или другой рабочий StatusNotifierItem host.

Проверить расширение: `gnome-extensions list --enabled | grep -i appindicator`.
В Ubuntu 26.04 его поставляет пакет `gnome-shell-ubuntu-extensions`.

На Kubuntu/Plasma, XFCE и других DE с рабочим StatusNotifierItem трей
работает как раньше. Это ограничение GNOME/Ubuntu, а не щита: `toralld`,
nftables и Tor от рабочего окружения не зависят.

### Автозапуск при загрузке

Отдельный переключатель в настройках GUI. По умолчанию **выключен**.

Когда включён:

- `torall.service` включается в systemd;
- пишется marker `/var/lib/torall/autostart`;
- при следующей загрузке демон стартует до `network-online.target`;
- сначала применяется fail-closed firewall, затем запускается Tor;
- после bootstrap и проверок щит сам переходит в `ON` без человека;
- если Tor или проверки падают — откат и сеть открывается.

Предупреждение: не включайте это на удалённой машине, к которой ходите по SSH.
При сбое Tor SSH может отвалиться до автоматического отката.

Выключение переключателя не меняет текущее состояние щита — только следующий
boot.

## Tor Browser

Обычный Tor Browser запускает **свой Tor**. Если запустить его при включённом
прозрачном Tor, его Tor пойдёт наружу через наш TransPort — получится Tor over
Tor или поломка. Поэтому «просто запустить вместе» нельзя.

Пока это не реализовано. В M6/Q5 нужно выбрать один из вариантов:

1. отдельный cgroup для Tor Browser + временное исключение в nftables;
2. локальный `SocksPort` нашего Tor и запуск Tor Browser через системный Tor;
3. временное выключение щита на время работы Tor Browser.

После выбора в GUI появится отдельная кнопка «Tor Browser». До этого
пользуйтесь Tor Browser отдельно, без включённого щита.

Обычный `go build ./...` собирает stub без GTK, поэтому `make check` не требует
GUI-библиотек. Для GUI нужен `-tags gui` и CGO.

Пока не сделано: системные уведомления, редактирование AllowLAN, stock
Kubuntu ISO, Plasma Wayland и HiDPI. GNOME проверен только как оконный режим:
трея там нет по причинам выше.

### Проверено на рабочем KDE (M5)

2026-12-04, Ubuntu 26.04.1 + `kubuntu-desktop`, Plasma 6.6.7, X11:

- GUI запускается, assets и Wails runtime загружаются;
- первый `torall status` поднимает `toralld` через D-Bus activation без sudo;
- GUI и трей работают на живом Plasma-десктопе;
- polkit-путь `org.torall.control` проходит для активной сессии;
- закрытие окна не выключает щит.

Это не stock Kubuntu ISO и не Wayland-сессия: их стоит проверить отдельно, но
для M5 KDE-специфика уже покрыта. GNOME отдельно не тестировался: там GUI
работает в оконном режиме (см. «GNOME» выше), а трей зависит от состояния
AppIndicator extension в дистрибутиве.

### Проверено: автозапуск при загрузке

2026-12-04, systemd-контейнер Ubuntu 26.04:

- `SetAutostart(true)` через D-Bus включает `torall.service` и пишет
  `/var/lib/torall/autostart`;
- после restart контейнера демон стартует сам, применяет firewall, поднимает
  Tor, автоматически подтверждает `pending_confirm`;
- итог: `phase: on`, `protected: true`, `torall check` → `IsTor: true`;
- `SetAutostart(false)` выключает unit и удаляет marker.

### Ручной чек-лист (в VM)

1. `torall on`, подтвердить, `torall status` → `on`.
2. `curl -sS https://check.torproject.org/api/ip` → `"IsTor": true`.
3. `curl -6 -sS https://ifconfig.me` → ошибка/таймаут.
4. Открыть сайт в браузере → работает, но медленнее.
5. `sudo systemctl stop torall-tor` → через пару секунд статус `degraded`,
   интернет пропадает, правила остаются.
6. `torall off` → сеть возвращается, статус `off`.
7. Если щит выключен — `torall on`, затем `sudo kill -9 $(pidof toralld)` → systemd
   перезапускает демон, состояние восстанавливается; при crash-loop
   срабатывает `torall-restore`.
8. `sudo reboot` → сеть как была, защита выключена.
9. `sudo torall restore` → чистое состояние.

Для D-Bus-проверки без root: `make dbus-smoke` (session bus, dry-run).

**Не проверяйте это на рабочей машине.** Для опытов — VM с снапшотом.

### Пройдено в KVM VM

2026-12-03, Ubuntu 26.04.1, `allow_lan: true` (чтобы SSH не отвалился):

- `on` → `IsTor: true`, IPv6 снаружи недоступен, DNS работает;
- `systemctl stop torall-tor` → `degraded`, трафик заблокирован, SSH жив;
- `off` → прямой IP, `IsTor: false`, таблица удалена;
- `kill -9` демона → systemd перезапустил, защита осталась;
- сломанный бинарь демона → guard через ~35 с открыл сеть (аварийный клапан);
- reboot → units inactive, таблицы нет, интернет прямой;
- запуск демона после reboot → `off` (boot-id), сеть осталась прямой;
- `restore` → чисто.

### Проверено в systemd-контейнере (M4)

2026-12-04, Ubuntu 26.04, privileged systemd-контейнер с отдельным netns
(не рабочая машина):

- `apt install ./torall_0.2.0~dev0-1_amd64.deb` — зависимости подтянулись;
- `torall on` → `on`, `protected: true`, HTTP 200 через Tor, `IsTor: true`,
  IPv6 blocked;
- `apt remove` при включённом щите → таблица `inet torall` удалена, юниты
  остановлены, прямой HTTP 200, conffile остался;
- `apt purge` → конфиг и Tor-данные удалены;
- AppArmor enforce-профиль загружен в AppArmor-namespace: `on/off` прошли без
  denials;
- `pkcheck` для `org.torall.control` на активной сессии возвращает 0
  (авторизация без пароля).

### Проверено на хосте (M3)

2026-12-03, Ubuntu 26.04:

- `torall status` без sudo → `on`, D-Bus-сервис `org.torall.Control1` активен;
- `torall newnym` без sudo → polkit разрешил, запрошены новые circuits;
- `torall check` → `IsTor: true`, IPv6 blocked, HTTP 200;
- `torall logs` и `status --json` работают;
- policy-файлы установлены в `/etc/dbus-1/system.d` и
  `/usr/share/polkit-1/actions`.

---

## Безопасность

- root только у `toralld`; setuid-бинарников нет.
- `toralld` ограничен AppArmor-профилем; `nft`, `systemctl`, `pkcheck` и `tor`
  запускаются как отдельные утилиты (`Ux`). Поэтому в unit стоит
  `NoNewPrivileges=no`: иначе AppArmor запрещает эти переходы. Остальной
  systemd-hardening сохранён. Если профиль мешает, его можно временно снять:
  `sudo apparmor_parser -R /etc/apparmor.d/usr.bin.toralld`.
- Только своя таблица `inet torall`; глобальный `flush ruleset` запрещён.
- Управление: polkit `org.torall.control` (`allow_active=yes`) и root-сокет
  0600 как fallback.
- Телеметрии нет.
- Прозрачный Tor не делает обычный браузер анонимным: fingerprint, cookies,
  WebRTC остаются. Для анонимности — Tor Browser/Tails/Whonix.
- Новые сборки лучше обкатывать в VM.

---

## Dry-run без root

Полный цикл демона и CLI можно прогнать, ничего не меняя:

```bash
make smoke
```

Скрипт поднимает `toralld --dry-run` на временном сокете, выполняет
`status → on --yes → status → off → status` и всё убирает. Ни nftables, ни
systemd, ни `/etc` не затрагиваются.

D-Bus-путь проверяется отдельно на приватном session bus:

```bash
make dbus-smoke
```

Вручную:

```bash
./bin/toralld --dry-run --socket /tmp/torall.sock \
  --state-dir /tmp/torall-state --log-level debug
# в другом терминале:
./bin/torall status --socket /tmp/torall.sock
./bin/torall on --socket /tmp/torall.sock --yes
./bin/torall off --socket /tmp/torall.sock
```

---

## Конфиг

`/etc/torall/config.json`:

```json
{
  "instance": "torall",
  "trans_port": 9040,
  "dns_port": 9053,
  "control_port": 9051,
  "virtual_network": "10.192.0.0/10",
  "allow_lan": false
}
```

- `allow_lan: false` — весь трафик, включая локальную сеть, идёт через Tor.
  Безопаснее, но ломает принтеры, NAS и SSH к своим машинам.
- `allow_lan: true` — RFC1918, link-local, CGNAT и multicast идут напрямую.
- `instance` — в v1 допускается только `torall`: unit и пути AppArmor
  захардкожены под него. Профили появятся позже.

---

## Ограничения

- **UDP не идёт через Tor.** QUIC/HTTP3, WireGuard, игры, VoIP, NTP
  блокируются. Браузеры обычно откатываются на TCP.
- **IPv6 блокируется целиком** (кроме loopback).
- **DNS**: Tor `DNSPort` принимает только UDP и только A/AAAA/PTR. TCP/53
  уходит через `TransPort` (не утечка, но медленнее). Системный конфиг DNS
  не меняется.
- **Fingerprint браузера не меняется.** Tor Browser запускает свой Tor и
  конфликтует с прозрачным Tor (Tor over Tor); для него нужен отдельный
  режим, см. раздел «Tor Browser».
- **Root-malware, ядро, DMA** — вне области. TorAll не заменяет Whonix/Qubes.
- **Captive portal, VPN, Docker/libvirt** могут требовать исключений.
- **Автозапуск** — только opt-in через отдельный переключатель, по умолчанию
  off; `.deb` юниты не включает. Причина: fail-closed и captive portal делают
  auto-on по умолчанию опасным.

---

## Тесты

```bash
make check         # gofmt + vet + go test
go test -race ./...
make smoke         # end-to-end dry-run через Unix-сокет
make dbus-smoke    # end-to-end dry-run через session D-Bus
make package       # .deb через nfpm
make package-check # dpkg-deb --info/--contents
make gui-build     # Wails GUI; нужны GTK4/WebKitGTK 6.0 dev
```

GitHub Actions на каждый push собирает `.deb` и проверяет install/remove в
чистом `ubuntu:26.04` контейнере (без `torall on`, чтобы тест оставался
детерминированным). Полный `on/off` покрывают `make smoke` и отдельный
systemd-контейнер. Release создаётся только по тегу `v*`.

- `internal/engine` — переходы состояний, откат, confirm-timeout,
  reconcile, recovery после падения.
- `internal/torctl` — протокол ControlPort (AUTHENTICATE/GETINFO).
- `internal/ipc` — Unix-сокет, SO_PEERCRED, отказ чужому UID и разбор
  гонки «ответ пришёл раньше, чем клиент дописал запрос».
- `internal/dbusapi` — system/session D-Bus, polkit через `pkcheck`,
  отказ при неавторизованном вызове.
- `internal/torrc` — реальный `tor --verify-config`.
- `internal/firewall` — парсинг `nft` в приватном netns (`unshare -rn`).
- `internal/state` — атомарная запись и fallback на `prev.json`.
- `internal/checks` — `torall check`: exit IP, DNS, IPv6, HTTP timings.
- `cmd/torall` — `--json` для plan/doctor/logs и команд управления,
  включая тесты на фейковом IPC-демоне.
- `internal/gui` — headless-логика GUI: D-Bus-клиент, настройки, проверки,
  маппинг статусов; тесты без GTK.
- `internal/boot` — opt-in автозапуск: marker, `systemctl enable/disable`,
  проверка эффективного состояния.
- `cmd/torall-gui` — Wails v3, трей и окно; собирается `make gui-build`,
  обычный `go build ./...` использует stub.

---

## Структура

```
cmd/torall/          CLI
cmd/toralld/         демон
cmd/torall-gui/      GUI (Wails v3, M5)
internal/config/     конфиг и валидация
internal/torrc/      генерация torrc + verify
internal/firewall/   генерация и применение nftables
internal/torctl/     systemd + ControlPort
internal/engine/     state machine, rollback, reconcile
internal/ipc/        Unix-сокет
internal/dbusapi/    D-Bus service/client + polkit
internal/checks/     exit IP, DNS, IPv6, HTTP timings
internal/state/      state.json / prev.json
internal/doctor/     диагностика
internal/dryrun/     фейковые бэкенды для --dry-run
internal/gui/        headless-логика GUI (без Wails/GTK)
internal/boot/       opt-in автозапуск: marker + systemctl enable
packaging/           nfpm, systemd, config, D-Bus/polkit, AppArmor, GUI, icons, man
scripts/             socket/D-Bus smoke, emergency restore
.github/workflows/   CI
```

План и решения — в `AGENTS.md` в корне workspace. В репозитории лежит
зеркало `AGENTS.md`; канонический файл — корневой.

---

## Лицензия

GPL-3.0-or-later. Полный текст — в `LICENSE`. Это значит, что использовать,
изменять и распространять TorAll можно свободно; распространение изменённых
версий требует предоставить их исходники под той же лицензией.
