<script lang="ts">
  import { tick } from 'svelte';
  import versionFile from '../../VERSION?raw';
  import { bridge, type Info, type Rect, type Shape, type Update } from './bridge';

  type Overlay = Shape & { kind: 'Square' | 'Rectangle' };
  type Edit = { crop: Rect; shapes: Overlay[]; active: number };
  type GeometryField = keyof Rect;
  type Edge = 'left' | 'right' | 'top' | 'bottom';
  const website = 'https://www.modelai.website/';
  const featureRequest = 'https://github.com/Abdullah-Hamad-Almousa/MAImg/issues/new?template=feature_request.yml';
  const version = versionFile.trim();
  const edges: { field: Edge; label: string }[] = [
    { field: 'left', label: 'Left' },
    { field: 'right', label: 'Right' },
    { field: 'top', label: 'Top' },
    { field: 'bottom', label: 'Bottom' },
  ];
  const geometryFields: { field: GeometryField; label: string }[] = [
    { field: 'width', label: 'Width' },
    { field: 'height', label: 'Height' },
    { field: 'x', label: 'X' },
    { field: 'y', label: 'Y' },
  ];
  const shapeLimit = 100;
  const previewCacheLimit = 16 * 1024 * 1024;
  let info = $state<Info | null>(null);
  let crop = $state<Rect>({ x: 0, y: 0, width: 1, height: 1 });
  let shapes = $state<Overlay[]>([]);
  let active = $state(-1);
  let cover = $derived<Overlay | undefined>(shapes[active]);
  let trims = $derived({
    left: crop.x,
    right: info ? info.width - crop.x - crop.width : 0,
    top: crop.y,
    bottom: info ? info.height - crop.y - crop.height : 0,
  });
  let canCropToCover = $derived(cover !== undefined &&
    cover.rect.x >= crop.x && cover.rect.y >= crop.y &&
    cover.rect.x + cover.rect.width <= crop.x + crop.width &&
    cover.rect.y + cover.rect.height <= crop.y + crop.height);
  let history = $state<Edit[]>([]);
  let step = $state(1);
  let frame = $state(0);
  let source = $state('');
  let busy = $state(false);
  let exporting = $state(false);
  let canceling = $state(false);
  let status = $state('');
  let aboutDialog = $state<HTMLDialogElement>();
  let aboutError = $state('');
  let checkingUpdates = $state(false);
  let update = $state<Update>();
  let updateError = $state('');
  let download = $state('');
  let playing = $state(false);
  let timer: ReturnType<typeof setTimeout>;
  let request = 0;
  let loops = 0;
  const cache = new Map<number, string>();
  let cachedLength = 0;
  let pendingPreview: Promise<string> | undefined;
  let viewport = $state<HTMLDivElement>();
  let addSquare = $state<HTMLButtonElement>();
  let viewportWidth = $state(0);
  let viewportHeight = $state(0);
  let scale = $derived(info ? Math.min(1, viewportWidth / info.width, viewportHeight / info.height) : 1);
  let animated = $derived((info?.frameCount ?? 0) > 1);

  function saveEdit() {
    history = [...history.slice(-99), { crop: { ...crop }, shapes: shapes.map(s => ({ ...s, rect: { ...s.rect } })), active }];
  }

  function undo() {
    const edit = history.at(-1);
    if (!edit) return;
    ({ crop, shapes, active } = edit);
    history = history.slice(0, -1);
  }

  function commitCover(rect: Rect) {
    if (!cover) return;
    const previous = cover.rect;
    if (rect.x === previous.x && rect.y === previous.y && rect.width === previous.width && rect.height === previous.height) return;
    saveEdit();
    cover.rect = rect;
  }

  const clamp = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value));

  function trimLimit(edge: Edge) {
    const span = edge === 'left' || edge === 'right' ? crop.width : crop.height;
    return trims[edge] + span - 1;
  }

  function applyTrim(edge: Edge, input: HTMLInputElement) {
    const value = input.valueAsNumber;
    if (info && !busy && Number.isInteger(value)) {
      const pixels = clamp(value, 0, trimLimit(edge));
      if (pixels !== trims[edge]) {
        const next = { ...trims, [edge]: pixels };
        saveEdit();
        crop = { x: next.left, y: next.top, width: info.width - next.left - next.right, height: info.height - next.top - next.bottom };
      }
    }
    input.value = String(trims[edge]);
  }

  function geometryMax(field: GeometryField) {
    if (!info || !cover) return undefined;
    const rect = cover.rect;
    switch (field) {
      case 'x': return info.width - rect.width;
      case 'y': return info.height - rect.height;
      case 'width':
      case 'height': {
        const width = info.width - rect.x;
        const height = info.height - rect.y;
        if (cover.kind === 'Square') return Math.min(width, height);
        return field === 'width' ? width : height;
      }
    }
  }

  function applyGeometry(field: GeometryField, input: HTMLInputElement) {
    if (!cover) return;
    const max = geometryMax(field);
    const value = input.valueAsNumber;
    if (max !== undefined && !busy && Number.isInteger(value)) {
      const sizeField = field === 'width' || field === 'height';
      const pixels = clamp(value, sizeField ? 1 : 0, max);
      const rect = cover.kind === 'Square' && sizeField
        ? { ...cover.rect, width: pixels, height: pixels }
        : { ...cover.rect, [field]: pixels };
      commitCover(rect);
    }
    input.value = String(cover.rect[field]);
  }

  function numberKeys(event: KeyboardEvent & { currentTarget: HTMLInputElement }, value: number, apply: (input: HTMLInputElement) => void) {
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'z' && event.currentTarget.value !== String(value)) {
      event.stopPropagation();
      return;
    }
    if (event.key === 'Enter') {
      event.preventDefault();
      apply(event.currentTarget);
    } else if (event.key === 'Escape') {
      event.currentTarget.value = String(value);
    }
  }

  function move(dx: number, dy: number, amount = step) {
    if (!info || !cover) return;
    const rect = cover.rect;
    commitCover({ ...rect, x: clamp(rect.x + dx * amount, 0, info.width - rect.width), y: clamp(rect.y + dy * amount, 0, info.height - rect.height) });
  }

  function add(kind: Overlay['kind']) {
    if (!info || shapes.length >= shapeLimit) return;
    const height = Math.max(1, Math.floor(Math.min(crop.width, crop.height) / 3));
    const width = kind === 'Square' ? height : Math.min(crop.width, Math.max(1, Math.floor(height * 1.6)));
    saveEdit();
    shapes.push({ kind, color: '#000000', rect: { x: crop.x + Math.floor((crop.width - width) / 2), y: crop.y + Math.floor((crop.height - height) / 2), width, height } });
    active = shapes.length - 1;
  }

  function cropToCover() {
    if (!cover || !canCropToCover) return;
    saveEdit();
    crop = { ...cover.rect };
    shapes.splice(active, 1);
    active = -1;
    document.getElementById('trim-left')?.focus();
  }

  function removeShape() {
    if (!cover) return;
    saveEdit();
    shapes.splice(active, 1);
    active = -1;
    if (document.activeElement !== viewport) void tick().then(() => addSquare?.focus());
  }

  function changeColor(color: string) {
    if (!cover || cover.color.toLowerCase() === color.toLowerCase()) return;
    saveEdit();
    cover.color = color;
  }

  function report(error: unknown) {
    status = error instanceof Error ? error.message : String(error);
  }

  function pause() {
    playing = false;
    clearTimeout(timer);
    request++;
  }

  async function showFrame(index: number) {
    const id = ++request;
    try {
      let value = cache.get(index);
      if (!value) {
        await pendingPreview?.catch(() => {});
        if (request !== id) return;
        const next = bridge().preview(index);
        pendingPreview = next;
        try {
          value = await next;
        } finally {
          if (pendingPreview === next) pendingPreview = undefined;
        }
        if (request !== id) return;
        while (cache.size && (cache.size >= 24 || cachedLength + value.length > previewCacheLimit)) {
          const oldest = cache.keys().next().value!;
          cachedLength -= cache.get(oldest)!.length;
          cache.delete(oldest);
        }
        if (value.length <= previewCacheLimit) {
          cache.set(index, value);
          cachedLength += value.length;
        }
      }
      if (request !== id) return;
      source = value;
      frame = index;
    } catch (error) {
      if (request !== id) return;
      pause();
      report(error);
    }
  }

  function schedule() {
    if (!playing || !info) return;
    timer = setTimeout(async () => {
      if (!playing || !info) return;
      if (frame === info.frameCount - 1) {
        loops++;
        if (info.loopCount < 0 || (info.loopCount > 0 && loops > info.loopCount)) {
          pause();
          return;
        }
      }
      await showFrame((frame + 1) % info.frameCount);
      schedule();
    }, Math.max(20, info.delays[frame] ?? 100));
  }

  function togglePlay() {
    if (playing) pause();
    else if (animated) {
      loops = 0;
      playing = true;
      if (info && frame === info.frameCount - 1) void showFrame(0).then(schedule);
      else schedule();
    }
  }

  function stepFrame(direction: number) {
    if (!info) return;
    pause();
    void showFrame((frame + direction + info.frameCount) % info.frameCount);
  }

  async function openImage() {
    if (busy) return;
    pause();
    busy = true;
    status = '';
    try {
      await pendingPreview?.catch(() => {});
      const next = await bridge().open();
      if (!next) return;
      info = next;
      crop = { x: 0, y: 0, width: next.width, height: next.height };
      source = '';
      frame = 0;
      cache.clear();
      cachedLength = 0;
      shapes = [];
      history = [];
      active = -1;
      await showFrame(0);
      viewport?.focus();
    } catch (error) {
      report(error);
    } finally {
      busy = false;
    }
  }

  async function exportImage() {
    if (!info || busy) return;
    pause();
    busy = true;
    exporting = true;
    status = 'Exporting…';
    try {
      const success = await bridge().exportImage({ crop: { ...crop }, shapes: shapes.map(({ rect, color }) => ({ rect: { ...rect }, color })) });
      status = success ? 'Export complete' : canceling ? 'Export canceled' : '';
    } catch (error) {
      report(error);
    } finally {
      busy = false;
      exporting = false;
      canceling = false;
    }
  }

  async function cancelExport() {
    canceling = true;
    try {
      await bridge().cancelExport?.();
    } catch (error) {
      canceling = false;
      report(error);
    }
  }

  function showAbout() {
    aboutError = '';
    aboutDialog?.showModal();
  }

  async function openWebsite(event: MouseEvent) {
    event.preventDefault();
    aboutError = '';
    try {
      await bridge().openWebsite();
    } catch {
      aboutError = 'Could not open the website. Enter www.modelai.website in your browser.';
    }
  }

  async function openFeatureRequest(event: MouseEvent) {
    event.preventDefault();
    aboutError = '';
    try {
      await bridge().openFeatureRequest();
    } catch {
      aboutError = 'Could not open the GitHub feature request form in your browser.';
    }
  }

  async function checkForUpdates() {
    checkingUpdates = true;
    update = undefined;
    updateError = '';
    download = '';
    try {
      update = await bridge().checkForUpdates();
      if (update.status === 'available' && update.downloads.length === 1) {
        download = update.downloads[0];
      }
    } catch (error) {
      updateError = error instanceof Error ? error.message : typeof error === 'string' ? error : 'Could not check for updates. Try again later.';
    } finally {
      checkingUpdates = false;
    }
  }

  async function openRelease(asset?: string) {
    updateError = '';
    try {
      const tag = update?.status === 'available' ? update.tag : undefined;
      await bridge().openRelease({ tag, asset });
    } catch {
      updateError = 'Could not open the GitHub release in your browser.';
    }
  }

  function keys(event: KeyboardEvent) {
    if (aboutDialog?.open) return;
    const key = event.key.toLowerCase();
    const command = event.ctrlKey || event.metaKey;
    if (command && ['o', 's', 'z'].includes(key)) {
      const input = event.target;
      if (key !== 'z' && input instanceof HTMLInputElement && input.type === 'number') input.blur();
      event.preventDefault();
      if (key === 'o') void openImage();
      if (key === 's') void exportImage();
      if (key === 'z' && !busy) undo();
    }
  }

  function canvasKeys(event: KeyboardEvent) {
    if (!cover || event.target !== viewport || busy) return;
    const directions: Record<string, [number, number]> = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
    const dir = directions[event.key];
    if (dir) {
      event.preventDefault();
      move(...dir, event.shiftKey ? 10 : step);
    } else if (event.key === 'Delete') removeShape();
  }
</script>

<svelte:window onkeydown={keys} ondragover={event => event.preventDefault()} ondrop={event => event.preventDefault()} />

<header class="toolbar">
  <div class="brand"><img class="brand-logo" src="./maiimg-logo.png" alt="" width="30" height="30" />MAImg</div>
  <button onclick={openImage} disabled={busy}><span aria-hidden="true">↗</span> Open</button>
  {#if info}<span class="metadata" title={info.name}>{#if info.name}<span class="filename">{info.name}</span> · {/if}{info.format.toUpperCase()} · {info.width} × {info.height} px</span>{/if}
  <div class="toolbar-actions">
    <button onclick={undo} disabled={!history.length || busy}><span aria-hidden="true">↶</span> Undo</button>
    {#if exporting && window.maiimg?.cancelExport}
      <button onclick={cancelExport} disabled={canceling}>{canceling ? 'Canceling…' : 'Cancel export'}</button>
    {:else}
      <button class="primary" onclick={exportImage} disabled={!info || busy}>Export copy <span aria-hidden="true">↗</span></button>
    {/if}
    <button onclick={showAbout}>About</button>
  </div>
</header>

<dialog class="about" bind:this={aboutDialog} aria-labelledby="about-title">
  <img class="about-logo" src="./maiimg-logo.png" alt="" width="96" height="96" />
  <h2 id="about-title">About MAImg</h2>
  <p class="about-version">Version {version}</p>
  <p>Crop animated GIFs, PNGs, and JPEGs with exact pixel controls. Use solid covers to hide details across every GIF frame.</p>
  <p>MAImg works offline and saves your edits to a new copy.</p>
  <div class="about-links">
    <a href={website} onclick={openWebsite}>www.modelai.website <span aria-hidden="true">↗</span></a>
    <a href={featureRequest} onclick={openFeatureRequest}>Recommend a feature <span aria-hidden="true">↗</span></a>
  </div>
  {#if aboutError}<p class="about-error" role="alert">{aboutError}</p>{/if}
  <div class="about-updates">
    <button onclick={checkForUpdates} disabled={checkingUpdates}>Check for updates</button>
    <div role="status">
      {#if checkingUpdates}
        <p>Checking GitHub for updates…</p>
      {:else if update?.status === 'current'}
        <p>MAImg is up to date.</p>
      {:else if update?.status === 'no-release'}
        <p>There is no published stable release on GitHub yet.</p>
      {:else if update?.status === 'available'}
        <p>MAImg {update.tag} is available.</p>
        {#if update.downloads.length === 0}<p>There is no download for this platform.</p>{/if}
      {/if}
    </div>
    {#if update?.status === 'available' && update.downloads.length > 0}
      <label class="update-download">
        Package
        <select bind:value={download}>
          <option value="" disabled>Choose a package</option>
          {#each update.downloads as asset (asset)}<option value={asset}>{asset}</option>{/each}
        </select>
      </label>
      <button onclick={() => openRelease(download)} disabled={!download}>Download from GitHub <span aria-hidden="true">↗</span></button>
    {/if}
    <button onclick={() => openRelease()}>{update?.status === 'available' ? 'Release notes' : 'View GitHub releases'} <span aria-hidden="true">↗</span></button>
    {#if updateError}<p class="about-error" role="alert">{updateError}</p>{/if}
  </div>
  <div class="about-actions"><button onclick={() => aboutDialog?.close()}>Close</button></div>
</dialog>

<div class="workspace">
  <main class="preview">
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions (The preview is a keyboard editing surface.) -->
    <div class="canvas" role="application" aria-label={cover ? "Image preview. Use arrow keys to move the cover." : "Image preview"} tabindex={info ? 0 : -1}
      bind:this={viewport} bind:clientWidth={viewportWidth} bind:clientHeight={viewportHeight} onkeydown={canvasKeys}>
      {#if info && source}
        <div class="image" style:width={info.width * scale + 'px'} style:height={info.height * scale + 'px'}>
          <img src={source} alt={info.name ?? "Source preview"} draggable="false" />
          {#each shapes as shape}
            <div class="cover-fill" aria-hidden="true" style:left={shape.rect.x * scale + 'px'} style:top={shape.rect.y * scale + 'px'}
              style:width={shape.rect.width * scale + 'px'} style:height={shape.rect.height * scale + 'px'}
              style:background-color={shape.color}></div>
          {/each}
          <div class="crop" aria-hidden="true" style:left={crop.x * scale + 'px'} style:top={crop.y * scale + 'px'}
            style:width={crop.width * scale + 'px'} style:height={crop.height * scale + 'px'}>
            <i></i><i></i><i></i><i></i>
          </div>
          {#if cover}
            <div class="shape-focus" aria-hidden="true" style:left={cover.rect.x * scale + 'px'} style:top={cover.rect.y * scale + 'px'}
              style:width={cover.rect.width * scale + 'px'} style:height={cover.rect.height * scale + 'px'}></div>
          {/if}
        </div>
      {:else if info}
        <p>{busy ? 'Loading preview…' : 'Preview unavailable'}</p>
      {:else}
        <div class="empty">
          <img class="empty-logo" src="./maiimg-logo.png" alt="" width="72" height="72" />
          <button class="primary" onclick={openImage} disabled={busy}>Open image</button>
          <span>GIF, PNG, or JPEG</span>
        </div>
      {/if}
    </div>
    <footer class="status">
      {#if animated}
        <div class="playback">
          <button title="Previous frame" aria-label="Previous frame" disabled={busy} onclick={() => stepFrame(-1)}>‹</button>
          <button title={playing ? 'Pause' : 'Play'} aria-label={playing ? 'Pause' : 'Play'} disabled={busy} onclick={togglePlay}>{playing ? 'Ⅱ' : '▶'}</button>
          <button title="Next frame" aria-label="Next frame" disabled={busy} onclick={() => stepFrame(1)}>›</button>
          <span>Frame {frame + 1} / {info?.frameCount}</span>
        </div>
      {/if}
      <span role="status" class="message">{status}</span>
      {#if info}<span class="zoom">{Math.round(scale * 100)}%</span>{/if}
    </footer>
  </main>

  <aside class="inspector" aria-label="Editing controls">
    <section aria-labelledby="crop-title">
      <h2 id="crop-title">Crop edges (px)</h2>
      <div class="geometry">
        {#each edges as { field, label }}
          <label>
            {label}
            <input id={'trim-' + field} type="number" value={info ? trims[field] : undefined} placeholder="—"
              min="0" max={trimLimit(field)} step="1" disabled={!info || busy}
              onchange={event => applyTrim(field, event.currentTarget)}
              onkeydown={event => numberKeys(event, trims[field], input => applyTrim(field, input))} />
          </label>
        {/each}
      </div>
      <div class="export-details">
        <span id="export-size-label">Export size</span>
        <output aria-labelledby="export-size-label">{info ? crop.width + ' × ' + crop.height + ' px' : '—'}</output>
      </div>
    </section>

    <section aria-labelledby="cover-title">
      <h2 id="cover-title">Covers</h2>
      <div class="split">
        <button bind:this={addSquare} disabled={!info || busy || shapes.length >= shapeLimit} onclick={() => add('Square')}>+ Square</button>
        <button disabled={!info || busy || shapes.length >= shapeLimit} onclick={() => add('Rectangle')}>+ Rectangle</button>
      </div>
      {#if shapes.length}
        <select aria-label="Selected cover" bind:value={active} disabled={busy}>
          <option value={-1}>Select a cover</option>
          {#each shapes as shape, index}
            <option value={index}>{shape.kind} {index + 1}</option>
          {/each}
        </select>
      {/if}
      {#if cover && info}
        <label class="color">Fill color <input type="color" value={cover.color} disabled={busy} onchange={event => changeColor(event.currentTarget.value)} /></label>
        <div class="geometry" role="group" aria-label="Cover size and position in pixels">
          {#each geometryFields as { field, label }}
            <label>
              {label}
              <input type="number" value={cover.rect[field]}
                min={field === 'x' || field === 'y' ? 0 : 1} max={geometryMax(field)} step="1"
                disabled={busy} onchange={event => applyGeometry(field, event.currentTarget)}
                onkeydown={event => numberKeys(event, cover?.rect[field] ?? 0, input => applyGeometry(field, input))} />
            </label>
          {/each}
        </div>
        <div class="split">
          <button disabled={busy || !canCropToCover} onclick={cropToCover}>Crop to shape</button>
          <button onclick={removeShape} disabled={busy}>Remove</button>
        </div>
        {#if !canCropToCover}<p class="cover-note">Move or resize the cover so it fits within the crop.</p>{/if}
        <div class="section-title"><h3>Move cover</h3>
          <div class="steps" role="group" aria-label="Movement step">
            <button aria-pressed={step === 1} disabled={busy} onclick={() => step = 1}>1 px</button>
            <button aria-pressed={step === 10} disabled={busy} onclick={() => step = 10}>10 px</button>
          </div>
        </div>
        <div class="dpad">
          <button class="up" aria-label="Move up" disabled={busy || cover.rect.y === 0} onclick={() => move(0, -1)}>↑</button>
          <button class="left" aria-label="Move left" disabled={busy || cover.rect.x === 0} onclick={() => move(-1, 0)}>←</button>
          <span aria-hidden="true">·</span>
          <button class="right" aria-label="Move right" disabled={busy || cover.rect.x + cover.rect.width >= info.width} onclick={() => move(1, 0)}>→</button>
          <button class="down" aria-label="Move down" disabled={busy || cover.rect.y + cover.rect.height >= info.height} onclick={() => move(0, 1)}>↓</button>
        </div>
      {/if}
      {#if animated && shapes.length}<p class="cover-note">Covers stay in place across all GIF frames.</p>{/if}
    </section>
  </aside>
</div>
