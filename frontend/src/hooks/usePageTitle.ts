import { useEffect } from 'react';
import { useLocation } from 'react-router';
import { useTranslation } from 'react-i18next';

import { PANEL_TITLE_KEYS } from '@/routes/panelRoutes';

const APP_NAME = 'XUI 中文进化版';

export function usePageTitle() {
  const { pathname } = useLocation();
  const { t } = useTranslation();

  useEffect(() => {
    const key = PANEL_TITLE_KEYS[pathname];
    const pageTitle = key ? t(key) : '';
    const title = pageTitle ? `${APP_NAME} · ${pageTitle}` : APP_NAME;
    const host = window.location.hostname;
    document.title = host ? `${host} - ${title}` : title;
  }, [pathname, t]);
}
