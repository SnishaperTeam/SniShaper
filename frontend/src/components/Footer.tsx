import React from 'react';
import { Link } from '@heroui/react';
import { useTranslation } from '../i18n/I18nContext';
import { OpenURL } from '../api/bindings';

const REPO_URL = 'https://github.com/SnishaperTeam/SniShaper';

/** Attribution footer pinned under the page content: copyright, AGPL
 *  license pointer, source and contact links. External targets go
 *  through OpenURL (system browser / mail handler), never the WebView. */
const Footer: React.FC = () => {
  const { t } = useTranslation();
  const links: { label: string; href: string }[] = [
    { label: 'AGPL-3.0-or-later', href: 'https://www.gnu.org/licenses/agpl-3.0.html' },
    { label: t('footer.source'), href: REPO_URL },
    { label: t('footer.license'), href: `${REPO_URL}/blob/main/LICENSE` },
    { label: t('footer.contact'), href: 'mailto:SniShaper@proton.me' },
  ];
  return (
    <footer className="flex shrink-0 flex-wrap items-center justify-center gap-1 px-4 py-2">
      <span className="select-none text-xs text-muted">
        SniShaper © 2026 SniShaper and JetCPP Team
      </span>
      {links.map((link) => (
        <React.Fragment key={link.href}>
          <span className="mx-1 select-none text-xs text-muted">·</span>
          <Link
            className="text-xs text-muted"
            href={link.href}
            onClick={(event) => {
              event.preventDefault();
              OpenURL(link.href);
            }}
          >
            {link.label}
          </Link>
        </React.Fragment>
      ))}
    </footer>
  );
};

export default Footer;
