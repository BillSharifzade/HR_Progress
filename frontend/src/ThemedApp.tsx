import { ConfigProvider, theme as antdTheme } from 'antd';
import ruRUBase from 'antd/locale/ru_RU';

import App from './App';
import { baseTokens, darkTokens } from './theme';
import { useThemeMode } from './theme/ThemeContext';

const RU_SHORT_MONTHS = [
  'Янв.', 'Февр.', 'Март', 'Апр.', 'Май', 'Июнь',
  'Июль', 'Авг.', 'Сент.', 'Окт.', 'Нояб.', 'Дек.',
];

const ruRU = {
  ...ruRUBase,
  DatePicker: {
    ...ruRUBase.DatePicker!,
    lang: {
      ...ruRUBase.DatePicker!.lang,
      shortMonths: RU_SHORT_MONTHS,
    },
  },
  Calendar: {
    ...ruRUBase.Calendar!,
    lang: {
      ...ruRUBase.Calendar!.lang,
      shortMonths: RU_SHORT_MONTHS,
    },
  },
};

export function ThemedApp() {
  const { mode } = useThemeMode();
  const isDark = mode === 'dark';
  return (
    <ConfigProvider
      locale={ruRU}
      theme={{
        token: isDark ? darkTokens : baseTokens,
        algorithm: isDark ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
      }}
    >
      <App />
    </ConfigProvider>
  );
}
