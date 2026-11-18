import { routes } from './app/routes';

// Only real destinations belong here. Configure the platform and LinkedIn
// when their public addresses are available; null renders an unavailable control.
export const navigation = {
  github: 'https://github.com/ppp16bit/tcc-project',
  documentation: 'https://github.com/ppp16bit/tcc-project/tree/master/caminho/docs',
  platform: routes.access,
  linkedin: null as string | null,
};

