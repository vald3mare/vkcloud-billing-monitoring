# cloud-manager

Приложение управляет расписанием ВМ, сохраняет метрики VK Cloud и формирует отчёты о расходах. Задачи настраиваются отдельно. Для сборки нужен Go 1.22 или новее.

## Биллинг VK Cloud

### Получение PID и доступ

1. Откройте личный кабинет VK Cloud, нажмите на имя проекта в шапке и скопируйте PID значком справа от проекта. PID начинается с `mcs`. `OS_PROJECT_ID` по-прежнему содержит OpenStack ID того же проекта для Nova, Cinder и Neutron. [Инструкция VK Cloud по получению PID](https://cloud.vk.ru/docs/ru/tools-for-using-services/vk-cloud-account/instructions/project-settings/manage#vk-cloud-account-project-pid).
2. Включите доступ по API. Для СУЗ нужны права чтения гранулярного отчёта биллинга выбранного проекта и получения списка ВМ через Nova. Для привязки дисков, снимков и публичных IP дополнительно нужен доступ к чтению соответствующих ресурсов в Cinder и Neutron. Биллинговая задача не требует прав на изменение ресурсов. [Авторизация в Billing API](https://github.com/vk-cs/docs-public/blob/bebd9fa8e0dfa18b7e7e311db29f01a55c1ed1a0/docs/ru/tools-for-using-services/api/api-spec/api-billing/api-billing.md).
3. В справочнике VK Cloud права на функции биллинга входят в роль «Администратор биллинга» (`mcs_admin_billing`), а просмотр ресурсов — в роль «Наблюдатель» (`mcs_viewer`). Роль администратора биллинга включает также управление балансом. Если требуется разделить доступ, используйте отдельную СУЗ для биллинга и оставьте права на чтение ресурсов у основной СУЗ. [Справочник ролей VK Cloud](https://github.com/vk-cs/docs-public/blob/bebd9fa8e0dfa18b7e7e311db29f01a55c1ed1a0/docs/ru/_includes/_iam_roles.md), [настройка СУЗ](https://github.com/vk-cs/docs-public/blob/bebd9fa8e0dfa18b7e7e311db29f01a55c1ed1a0/docs/ru/access/iam/instructions/service-account-manage/service-account-manage.md).

По умолчанию биллинг использует тот же проектный токен Keystone, что и инвентаризация. Если для чтения отчёта используется отдельная учётная запись Keystone, задайте `VK_BILLING_OS_USERNAME` и `VK_BILLING_OS_PASSWORD`. При необходимости задайте `VK_BILLING_OS_USER_DOMAIN_ID` или `VK_BILLING_OS_USER_DOMAIN_NAME`. Адрес Keystone и OpenStack ID проекта берутся из действующих `OS_*` настроек. Если VK Cloud выдал отдельный Bearer-токен с доступом к Billing API, его можно передать в `VK_BILLING_BEARER_TOKEN`. Он имеет приоритет для Billing API и обновляется вне приложения. Инвентаризация продолжает использовать обычный токен Keystone. [Спецификация Billing API](https://github.com/vk-cs/docs-public/blob/bebd9fa8e0dfa18b7e7e311db29f01a55c1ed1a0/docs/ru/tools-for-using-services/api/api-spec/api-billing/assets/api-billing.json).

### Конфигурация

```json
{
  "billing": {
    "enabled": false,
    "project_pid": "",
    "schedule": {
      "interval": "24h",
      "timeout": "5m"
    },
    "output_dir": "reports/billing"
  }
}
```

- `enabled` включает периодическую задачу. Биллинг по умолчанию выключен, поэтому секцию можно опустить в существующих конфигурациях.
- `project_pid` задаёт биллинговый PID. Заполните его для периодического и ручного запусков.
- `schedule.interval` задаёт интервал обновления, а `schedule.timeout` ограничивает время выполнения задачи.
- `output_dir` указывает каталог расходов. Итоговый отчёт читает архив `metrics-*.json` из `metrics.output_dir`, в том числе при выключенном сборе метрик. Относительные пути вычисляются от рабочего каталога процесса. В поставляемом unit-файле это `/var/lib/cloud-manager`.
- `calendar.timezone` определяет границы месяца и часовой пояс отчёта Billing API. Укажите имя зоны IANA. По умолчанию используется `Europe/Moscow`.

### Отчёты и ручной запуск

- `billing-YYYY-MM.json` и `billing-YYYY-MM.csv` обновляются с начала месяца по текущий локальный день включительно.
- `monthly-YYYY-MM.json` и `monthly-YYYY-MM.csv` охватывают завершённый календарный месяц. При запуске и в следующих циклах задача проверяет наличие обоих файлов за предыдущий месяц и формирует их, если пары нет.
- Суммы берутся из `money` и `bonus` Billing API. JSON хранит их десятичными строками. Повторный запуск пересобирает отчёт из свежего ответа и атомарно заменяет каждый файл.
- В JSON есть общие суммы, расходы по ВМ и отдельный раздел `unattributed`. В каждом CSV одна строка соответствует одной ВМ. Начисления за удалённые ВМ включаются по UUID вычислительного ресурса с `absent_from_nova: true`. Имя указывается, если оно доступно. Связанные ресурсы попадают в расходы ВМ при подтверждённой привязке на день начисления.
- Итоговая статистика рассчитывается из исходных точек с ключом «выражение запроса, namespace, метки, timestamp». При повторе используется последнее валидное значение. Полнота показывает долю интервалов месяца с валидной точкой. Если шаг менялся, для серии используется самый мелкий шаг из архива за месяц. Статусы `missing`, `partial` и `complete` показывают полноту метрик. Пропущенные файлы с ошибками чтения перечисляются в `monitoring_archive_issues`.

Для запоздавших начислений повторно сформируйте нужный месяц. Флаг `-billing-month` запускает только биллинг и работает при `billing.enabled: false`, если задан PID. Для текущего месяца он обновляет `billing-*`, для прошедшего — `monthly-*`.

```bash
cloud-manager -config /etc/cloud-manager/config.json -billing-month 2026-12
```

Для проверки настроек без запросов к облаку добавьте `-check-config`. При ручном запуске используйте тот же рабочий каталог и окружение, что у службы, если пути отчётов относительные.
