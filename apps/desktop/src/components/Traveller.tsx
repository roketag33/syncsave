// A player, as the traveller of the site (players.png): one cape by player,
// never yellow, which is the save. A drawing: the name beside it says who.
import { capeOf, capes } from '../model/library';
import type { LibraryProfile } from '../api/client';

export function Traveller({ player }: { player: LibraryProfile | null }) {
  return <span className="traveller" data-cape={player ? capeOf(player) : capes} aria-hidden="true" />;
}
