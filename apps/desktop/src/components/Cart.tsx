// A game on the shelf. With a cover, its box, in the proportions of the cover;
// else what its console reads, from carts.png, and behind its window the small
// picture of the game, or a label drawn for it.
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from 'react';
import type { LocalApi } from '../api/client';
import { picturesOf } from '../model/pictures';
import { boxOf, fitsBig, labelOf, letterOf, shapeNames, shapes, type ShapeName } from '../model/shelf';

/** The proportions of the covers already seen: a box keeps its size when it comes back. */
const proportions = new Map<string, number>();

/** How far from the window a picture is asked for, and let go. */
const near = '0px 600px';

/**
 * The picture of a game while it is near; it leaves the page further away. In
 * a web view that cannot tell, every one is near.
 */
function Picture({
  api,
  id,
  cover,
  round,
  onShown,
  onFailed,
}: {
  api: LocalApi;
  id: string;
  cover: boolean;
  round: boolean;
  /** Its width for a height of one. */
  onShown: (ratio: number) => void;
  onFailed: () => void;
}) {
  const place = useRef<HTMLSpanElement>(null);
  const [src, setSrc] = useState<string | null>(null);
  const [fit, setFit] = useState('');
  const failed = useRef(onFailed);
  useEffect(() => {
    failed.current = onFailed;
  });
  useEffect(() => {
    let forget: (() => void) | undefined;
    const come = () => {
      forget ??= picturesOf(api).want(id, setSrc, () => failed.current());
    };
    const go = () => {
      forget?.();
      forget = undefined;
      setSrc(null);
    };
    const el = place.current;
    if (!el || typeof IntersectionObserver === 'undefined') {
      come();
      return () => forget?.();
    }
    const sight = new IntersectionObserver((entries) => (entries.at(-1)?.isIntersecting ? come() : go()), {
      root: el.closest('.shelf__row'),
      rootMargin: near,
    });
    sight.observe(el);
    return () => {
      sight.disconnect();
      forget?.();
    };
  }, [api, id]);
  return (
    <span ref={place} className="cart__picture">
      {src === null ? null : (
        <img
          src={src}
          alt=""
          className={cover ? 'is-fine' : fit}
          onError={() => onFailed()}
          onLoad={(e) => {
            const { naturalWidth: w, naturalHeight: h, clientWidth, clientHeight } = e.currentTarget;
            if (w === 0 || h === 0) return;
            onShown(w / h);
            if (cover || clientHeight === 0) return;
            // Whole when filling the label would cut more than a quarter of it.
            const cut = w / h / (clientWidth / clientHeight);
            const whole = !round && Math.min(cut, 1 / cut) < 0.75;
            // Pixels grow as squares; a larger picture shrinks smoothly.
            setFit([whole ? 'is-whole' : '', w > 200 ? 'is-fine' : w > 64 ? 'is-middling' : ''].join(' ').trim());
          }}
        />
      )}
    </span>
  );
}

/** Eight squares light up in turn, as large as the pixels of the drawings. */
function Loader() {
  return (
    <span className="cart__loader" data-testid="cover-coming">
      {Array.from({ length: 8 }, (_, i) => (
        <i key={i} />
      ))}
    </span>
  );
}

export function Cart({
  id,
  name,
  shape: shapeName,
  box = 1,
  image,
  cover = false,
  coming = false,
  api,
}: {
  id: string;
  name: string;
  shape: ShapeName;
  /** The proportions of the boxes of its console, until the cover tells its own. */
  box?: number;
  image?: string;
  /** The picture is a cover, not an icon. */
  cover?: boolean;
  /** Its cover is on its way. */
  coming?: boolean;
  api: LocalApi;
}) {
  const shape = shapes[shapeName];
  /** The picture that could not be read: the drawn label takes its place. */
  const [failed, setFailed] = useState<string>();
  /** The picture that showed: a box has its proportions. */
  const [seen, setSeen] = useState<string | undefined>(() => (image !== undefined && proportions.has(image) ? image : undefined));
  const [first] = useState(image);
  const shown = image !== undefined && image !== failed ? image : undefined;
  // A cover that comes while the player looks takes the place of the cartridge
  // once it is there; one known from the start has its box at once.
  const boxed = shown !== undefined && cover && (seen === shown || shown === first);
  const ratio = (shown === undefined ? undefined : proportions.get(shown)) ?? box;
  /** Its place on the shelf, in pixels of the drawing. */
  const [place, setPlace] = useState(() => (cover ? boxOf(ratio).w : shape.w));
  const drawn = boxed ? boxOf(ratio, place) : shape;
  const { colour, view } = labelOf(id);
  const [x, y, w, h] = drawn.label;

  const self = useRef<HTMLSpanElement>(null);
  /**
   * A game in sight keeps its place: its box fits in it, so that no cover
   * moves the shelf. Out of sight, the place follows the box.
   */
  const settle = (wanted: number) => {
    const game = self.current?.closest('li');
    const row = game?.parentElement;
    if (!game || !row || wanted === place) return;
    const before = game.offsetLeft + game.offsetWidth <= row.scrollLeft;
    if (!before && game.offsetLeft < row.scrollLeft + row.clientWidth) return;
    setPlace(wanted);
  };
  // A place that changes before the part in sight must not push it.
  const width = useRef(place);
  useLayoutEffect(() => {
    const grown = place - width.current;
    width.current = place;
    const game = self.current?.closest('li');
    const row = game?.parentElement;
    if (grown === 0 || !game || !row || !self.current || game.offsetLeft >= row.scrollLeft) return;
    row.scrollLeft += (grown * self.current.offsetWidth) / place;
  }, [place]);

  const style = {
    '--w': drawn.w,
    '--h': drawn.h,
    '--at': shapeNames.indexOf(shapeName),
    '--lx': x,
    '--ly': y,
    '--lw': w,
    '--lh': h,
    '--colour': colour,
    '--view': view,
    '--letter': letterOf(name, drawn),
    // Lines of 5.4 pixels of the drawing at most (4.6 on paper), and of 4 on the game chosen (styles.css).
    '--lines': drawn.round ? 3 : Math.floor((h - 1) / 5.4),
    '--more-lines': drawn.round ? 3 : Math.floor((h - 1) / 4),
  } as CSSProperties;
  // The label drawn for a game without a picture would only flash before one.
  const reading = shown !== undefined && seen !== shown;
  const waits = coming || (cover && reading && !boxed);
  return (
    <span ref={self} className="cart__place" style={{ '--place': Math.max(place, drawn.w) } as CSSProperties}>
      <span
        className={['cart', boxed ? 'cart--box' : drawn.round ? 'cart--round' : ''].join(' ').trim()}
        style={style}
        data-shape={boxed ? 'box' : shapeName}
        aria-hidden="true"
      >
        {shapeName === 'none' ? null : (
          <span className={reading ? 'cart__label cart__label--reading' : 'cart__label'} data-colour={colour} data-view={view} />
        )}
        {shapeName !== 'none' && shown === undefined ? (
          <span className={fitsBig(name, drawn) ? 'cart__name cart__name--big' : 'cart__name'}>
            <span>{name}</span>
          </span>
        ) : null}
        {shown === undefined ? null : (
          <span className="cart__label cart__label--picture">
            <Picture
              key={shown}
              api={api}
              id={shown}
              cover={cover}
              round={shape.round === true}
              onShown={(r) => {
                if (cover) {
                  proportions.set(shown, r);
                  settle(boxOf(r).w);
                }
                setSeen(shown);
              }}
              onFailed={() => setFailed(shown)}
            />
          </span>
        )}
        {waits ? <span className="cart__veil" /> : null}
        <span className="cart__shape" />
        {waits ? <Loader /> : null}
      </span>
    </span>
  );
}
