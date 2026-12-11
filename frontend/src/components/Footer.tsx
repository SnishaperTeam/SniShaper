import React from 'react';
import { Box, Link, Typography } from '@mui/material';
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
    <Box
      component="footer"
      sx={{
        display: 'flex',
        flexWrap: 'wrap',
        justifyContent: 'center',
        alignItems: 'center',
        gap: 0.25,
        py: 0.5,
        px: 1,
        flexShrink: 0,
      }}
    >
      <Typography variant="caption" sx={{ color: 'text.secondary', userSelect: 'none' }}>
        SniShaper © 2026 SniShaper and JetCPP Team
      </Typography>
      {links.map((link) => (
        <React.Fragment key={link.href}>
          <Typography variant="caption" sx={{ color: 'text.secondary', mx: 0.25, userSelect: 'none' }}>
            ·
          </Typography>
          <Link
            variant="caption"
            href={link.href}
            onClick={(event) => {
              event.preventDefault();
              OpenURL(link.href);
            }}
            sx={{ color: 'text.secondary' }}
          >
            {link.label}
          </Link>
        </React.Fragment>
      ))}
    </Box>
  );
};

export default Footer;
