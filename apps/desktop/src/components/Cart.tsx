// A game as what its console reads: the shape of carts.png, and behind its
// window the picture this device has of the game, else a label drawn for it.
import { useEffect, useRef, useState, type CSSProperties } from 'react';
import type { LocalApi } from '../api/client';
import { fitsBig, labelOf, letterOf, shapeNames, shapes, type ShapeName } from '../model/shelf';

/** The pictures already read, by id: an id is the hash of its content, it never goes stale. */
const pictures = new WeakMap<LocalApi, Map<string, Promise<string>>>();

function readPicture(api: LocalApi, id: string): Promise<string> {
  let known = pictures.get(api);
  if (!known) pictures.set(api, (known = new Map()));
  let picture = known.get(id);
  if (!picture) {
    picture = api.gameImage({ image_id: id }).then((image) => `data:image/png;base64,${image.png}`);
    known.set(id, picture);
    // Asked again when the game is next shown.
    picture.catch(() => known.delete(id));
  }
  return picture;
}

/** The picture of a game, read once it is in sight; null while there is none to show. */
function Picture({ api, id, round, onFailed }: { api: LocalApi; id: string; round: boolean; onFailed: () => void }) {
  const place = useRef<HTMLSpanElement>(null);
  const [src, setSrc] = useState<string | null>(null);
  const [fit, setFit] = useState('');
  const failed = useRef(onFailed);
  useEffect(() => {
    failed.current = onFailed;
  });
  useEffect(() => {
    let live = true;
    const read = () =>
      void readPicture(api, id).then(
        (url) => live && setSrc(url),
        () => live && failed.current(),
      );
    const el = place.current;
    if (!el || typeof IntersectionObserver === 'undefined') {
      read();
      return () => {
        live = false;
      };
    }
    const seen = new IntersectionObserver((entries) => {
      if (!entries.some((e) => e.isIntersecting)) return;
      seen.disconnect();
      read();
    });
    seen.observe(el);
    return () => {
      live = false;
      seen.disconnect();
    };
  }, [api, id]);
  return (
    <span ref={place} className="cart__picture">
      {src === null ? null : (
        <img
          src={src}
          alt=""
          className={fit}
          onError={() => onFailed()}
          onLoad={(e) => {
            const { naturalWidth: w, naturalHeight: h, clientWidth, clientHeight } = e.currentTarget;
            if (w === 0 || h === 0 || clientHeight === 0) return;
            // Whole when filling the label would cut more than a quarter of it.
            const cut = (w / h) / (clientWidth / clientHeight);
            const whole = !round && Math.min(cut, 1 / cut) < 0.75;
            // Pixels grow as squares; a larger picture shrinks smoothly.
            setFit([whole ? 'is-whole' : '', w > 200 ? 'is-fine' : w > 64 ? 'is-middling' : ''].join(' ').trim());
          }}
        />
      )}
    </span>
  );
}

export function Cart({ id, name, shape: shapeName, image, api }: { id: string; name: string; shape: ShapeName; image?: string; api: LocalApi }) {
  const shape = shapes[shapeName];
  const { colour, view } = labelOf(id);
  const [x, y, w, h] = shape.label;
  /** The picture that could not be read: the drawn label takes its place. */
  const [failed, setFailed] = useState<string>();
  const shown = image !== undefined && image !== failed ? image : undefined;
  const style = {
    '--w': shape.w,
    '--h': shape.h,
    '--at': shapeNames.indexOf(shapeName),
    '--lx': x,
    '--ly': y,
    '--lw': w,
    '--lh': h,
    '--colour': colour,
    '--view': view,
    '--letter': letterOf(name, shape),
    // Lines of 5.4 pixels of the drawing at most (4.6 on paper), and of 4 on the game chosen (styles.css).
    '--lines': shape.round ? 3 : Math.floor((h - 1) / 5.4),
    '--more-lines': shape.round ? 3 : Math.floor((h - 1) / 4),
  } as CSSProperties;
  return (
    <span className={shape.round ? 'cart cart--round' : 'cart'} style={style} data-shape={shapeName} aria-hidden="true">
      {shapeName === 'none' ? null : (
        <span className="cart__label" data-colour={colour} data-view={view}>
          {shown === undefined ? null : <Picture key={shown} api={api} id={shown} round={shape.round === true} onFailed={() => setFailed(shown)} />}
        </span>
      )}
      <span className="cart__shape" />
      {shapeName === 'none' || shown !== undefined ? null : (
        <span className={fitsBig(name, shape) ? 'cart__name cart__name--big' : 'cart__name'}>
          <span>{name}</span>
        </span>
      )}
    </span>
  );
}
