// Account menu and setting up a second factor
export default {
  menu: {
    label: 'Аккаунт',
    search: 'Поиск по разделам',
    signOut: 'Выйти',
  },
  theme: {
    label: 'Тема',
    light: 'Светлая',
    dark: 'Тёмная',
    system: 'Система',
  },
  mfa: {
    enterCode: 'Введите 6 цифр из приложения',
    qrLabel: 'QR-код для приложения-аутентификатора',
    step1: '1. Отсканируйте код в Google Authenticator, 1Password, Aegis или другом приложении.',
    manualKey: 'Не сканируется? Введите ключ вручную:',
    step2: '2. Введите шестизначный код из приложения.',
    confirm: 'Подтвердить',
    demo: 'Демо: подойдут любые 6 цифр.',
    connected: 'Приложение подключено. Сохраните резервные коды — они выручат, если телефон потеряется. Каждый код работает один раз.',
    copyCodes: 'Скопировать коды',
    savedCodes: 'Я сохранил коды',
  },
}
