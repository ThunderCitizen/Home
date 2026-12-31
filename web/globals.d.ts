export {};

interface RouteMetaEntry {
  route_id: string;
  name: string;
  color: string;
  text_color: string;
  terminals: string[];
}

interface ThemeColorsMap {
  [key: string]: string;
}

interface MapTileHandle {
  addTo: (map: unknown) => MapTileHandle;
  swap: () => void;
  getAttribution?: () => string;
}

declare global {
  interface Window {
    RouteMeta?: {
      entries?: RouteMetaEntry[];
    };
    ThunderMapTiles?: () => MapTileHandle;
    ThemeColors?: () => ThemeColorsMap;
    escapeHtml?: (str: unknown) => string;
    isTouch?: () => boolean;
    isMobile?: () => boolean;
  }
}
