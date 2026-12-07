# VPN-панель, бета

## Что нужно
Чистый сервер Ubuntu 26.04 или 24.04 (amd64) и домен с A-записью на него (без проксирования Cloudflare, без AAAA, если IPv6 не настроен).
Свободные порты 80 и 443. Профили VLESS (Xray) работают на TCP 443, Hysteria 2 (официальный сервер) на UDP 443
(откройте UDP 443 и в файрволе хостинга, если он есть).

## Установка из приватного репозитория по SSH
На сервере создайте ключ только для чтения этого репозитория:

    ssh-keygen -t ed25519 -f ~/.ssh/vpnpanel -N ""
    cat ~/.ssh/vpnpanel.pub

Добавьте показанную строку в GitHub: репозиторий → Settings → Deploy keys → Add deploy key.
Галочку "Allow write access" не ставьте. Затем:

    sudo apt-get update && sudo apt-get install -y git
    GIT_SSH_COMMAND="ssh -i ~/.ssh/vpnpanel" git clone git@github.com:maratrubinov-creator/vpnpanel.git
    sudo bash vpnpanel/install.sh ваш.домен

При первом подключении SSH спросит про отпечаток github.com. Сверьте его с отпечатком из документации GitHub и ответьте yes.

Сохраните адрес панели и пароль. В панели откройте устройство и добавьте его подписку в v2rayNG, v2rayN или Happ
(нужно ядро Xray 26.3.27 или новее; обновите приложение).

## Обновление (ключи, устройства и пароль сохраняются)
    GIT_SSH_COMMAND="ssh -i ~/.ssh/vpnpanel" git -C ~/vpnpanel pull && sudo bash ~/vpnpanel/update.sh

При ошибке update.sh сам возвращает прежнюю версию.

## Команды
    sudo -u vpnpanel vpnpanel info                          # адрес панели
    sudo -u vpnpanel vpnpanel passwd && sudo systemctl restart vpnpanel   # новый пароль
    sudo bash install.sh ваш.домен vpnpanel-backup.json     # перенос на новый сервер
    sudo bash uninstall.sh                                  # удалить всё

## Ограничения беты
- Не проверялась на настоящем сервере с Xray и Caddy.
- Самопроверка идёт внутри сервера. Доступность из вашей сети проверяйте с устройства.
- Нельзя сменить домен и транспорт из панели.
- Сайт из папки site одинаков у всех копий. Лучше добавить свои тексты и фото в /var/www/vpnpanel-site:
  после изменений update.sh сайт не перезаписывает.
- Настройки лежат в JSON-файле, панель написана на Go (в ТЗ: Rust и SQLite).
- Исходный код в папке src. Сборка: cd src && CGO_ENABLED=0 go build -o ../vpnpanel
