import { useContext } from 'solid-js';
import { AppContext, type AppContextValue } from './context';

export function useApp(): AppContextValue {
  return useContext(AppContext);
}
