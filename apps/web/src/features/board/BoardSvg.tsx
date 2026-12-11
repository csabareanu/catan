import { useId, type KeyboardEvent as ReactKeyboardEvent, type ReactNode } from 'react'
import type {
  BoardData,
  BoardEdge,
  BoardHex,
  BoardPort,
  ResourceType,
  Terrain,
} from './boardApi'
import {
  useBoardViewport,
  type BoardLayout,
  type ScreenPoint,
} from './useBoardViewport'
import { useSettings } from '../settings/useSettings'
import { BoardTerrainPatterns } from './BoardTerrainPatterns'
import terrainAtlas from '../../assets/terrain-atlas.webp'

const HEX_RADIUS = 44
const LATTICE_X_SCALE = Math.sqrt(3) / 2
const LATTICE_Y_SCALE = 0.5
const VIEWBOX_PADDING = 72
const PORT_OFFSET = 26

const TERRAIN_LABELS: Record<Terrain, string> = {
  forest: 'Forest',
  pasture: 'Pasture',
  fields: 'Fields',
  hills: 'Hills',
  mountains: 'Mountains',
  desert: 'Desert',
}

const RESOURCE_LABELS: Record<ResourceType, string> = {
  lumber: 'Lumber',
  wool: 'Wool',
  grain: 'Grain',
  brick: 'Brick',
  ore: 'Ore',
}

const RESOURCE_SYMBOLS: Record<ResourceType, string> = {
  lumber: '↟',
  wool: '✦',
  grain: '✣',
  brick: '▰',
  ore: '◈',
}

type TerrainPresentation = {
  resourceType: ResourceType | null
  symbol: string
}

const TERRAIN_PRESENTATION: Record<Terrain, TerrainPresentation> = {
  forest: { resourceType: 'lumber', symbol: RESOURCE_SYMBOLS.lumber },
  pasture: { resourceType: 'wool', symbol: RESOURCE_SYMBOLS.wool },
  fields: { resourceType: 'grain', symbol: RESOURCE_SYMBOLS.grain },
  hills: { resourceType: 'brick', symbol: RESOURCE_SYMBOLS.brick },
  mountains: { resourceType: 'ore', symbol: RESOURCE_SYMBOLS.ore },
  desert: { resourceType: null, symbol: '—' },
}

const TERRAIN_LEGEND: Terrain[] = [
  'forest',
  'pasture',
  'fields',
  'hills',
  'mountains',
  'desert',
]

const SETTLEMENT_SHAPE_PATH = 'M-6.5 5.5V-1.5L0-7L6.5-1.5V5.5Z'
const CITY_SHAPE_PATH = 'M-8 5.5V-1.5L-4-5L0-1.5L4-5L8-1.5V5.5Z'

type EdgePoints = [ScreenPoint, ScreenPoint]
type BoardOverlayCorner = 'top-left' | 'top-right' | 'bottom-left' | 'bottom-right'

export type BoardPieceColor = 'human' | 'sable' | 'moss' | 'clay'

export type BoardPlayerStructures = {
  seatNumber: number
  ownerLabel: string
  color: BoardPieceColor
  settlementVertexIDs: string[]
  cityVertexIDs: string[]
  roadEdgeIDs: string[]
  recentSettlementVertexIDs?: string[]
  recentRoadEdgeIDs?: string[]
}

export type BoardPlacementChoices = {
  options: Array<{
    settlement_vertex_id: string
    road_edge_id: string
  }>
  selectedSettlementVertexID: string | null
  selectedRoadEdgeID: string | null
  onSelectSettlement: (settlementVertexID: string) => void
  onSelectRoad: (roadEdgeID: string) => void
}

type BoardSvgProps = {
  board: BoardData
  playerStructures?: BoardPlayerStructures[]
  placementChoices?: BoardPlacementChoices
  toolbarStart?: ReactNode
  toolbarOverlay?: ReactNode
}

export function BoardSvg({
  board,
  playerStructures = [],
  placementChoices,
  toolbarStart,
  toolbarOverlay,
}: BoardSvgProps) {
  const { boardAppearance } = useSettings()
  const seaID = useId().replace(/[^a-zA-Z0-9_-]/g, '')
  const seaGradientID = `${seaID}-gradient`
  const seaWavesID = `${seaID}-waves`
  const terrainPatternPrefix = `${seaID}-terrain`
  const isIllustrated = boardAppearance === 'illustrated'
  const hasBoard = board.hexes.length > 0
  const initialLayout = hasBoard ? createLayout(board) : null
  const {
    boardShellRef,
    boardView,
    viewBox,
    canZoomIn,
    canZoomOut,
    zoomIn,
    zoomOut,
    resetZoom,
    handleDoubleClick,
    handleKeyDown,
    handlePointerCancel,
    handlePointerDown,
    handlePointerMove,
    handlePointerUp,
  } = useBoardViewport({ board, layout: initialLayout })

  if (!initialLayout) {
    return (
      <div className="board-renderer board-renderer-empty" role="status">
        <p className="board-renderer-empty-title">No board tiles to display.</p>
        <p>The preview did not include any terrain tiles.</p>
      </div>
    )
  }

  const layout = initialLayout
  const titleID = 'board-svg-title'
  const descriptionID = 'board-svg-description'
  const coastline = coastlinePath(board, layout.vertexPoints)
  const toolbarOverlayCorner = placementChoices
    ? leastOccupiedPlacementCorner(board, layout, placementChoices)
    : 'top-left'
  const toolbar = (
    <div className="board-svg-toolbar">
      {toolbarOverlay && (
        <div className={`board-svg-toolbar-overlay board-svg-toolbar-overlay-${toolbarOverlayCorner}`}>
          {toolbarOverlay}
        </div>
      )}
      {toolbarStart && (
        <div className="board-svg-toolbar-start">{toolbarStart}</div>
      )}
      <div
        className="board-svg-controls"
        role="toolbar"
        aria-label="Board view controls"
      >
        <button
          className="board-svg-control board-svg-control-secondary"
          type="button"
          aria-label="Zoom out"
          title="Zoom out"
          onClick={zoomOut}
          disabled={!canZoomOut}
        >
          <svg aria-hidden="true" viewBox="0 0 24 24">
            <path d="M5 12h14" />
          </svg>
        </button>
        <button
          className="board-svg-control board-svg-control-secondary board-svg-fit-control"
          type="button"
          aria-label="Fit board"
          title="Fit board"
          onClick={resetZoom}
          disabled={!canZoomOut}
        >
          <svg aria-hidden="true" viewBox="0 0 24 24">
            <path d="M8 4H4v4M16 4h4v4M20 16v4h-4M4 16v4h4" />
          </svg>
        </button>
        <button
          className="board-svg-control"
          type="button"
          aria-label="Zoom in"
          title="Zoom in"
          onClick={zoomIn}
          disabled={!canZoomIn}
        >
          <svg aria-hidden="true" viewBox="0 0 24 24">
            <path d="M12 5v14M5 12h14" />
          </svg>
        </button>
        <span className="board-svg-zoom-status" aria-live="polite">
          Board zoom {Math.round(boardView.zoom * 100)}%
        </span>
      </div>
    </div>
  )

  return (
    <div className="board-renderer">
      <div
        ref={boardShellRef}
        className={`board-svg-shell${boardView.zoom > 1 ? ' board-svg-shell-zoomed' : ''}`}
        role="region"
        aria-label="Interactive board viewport"
        tabIndex={0}
        onDoubleClick={handleDoubleClick}
        onKeyDown={handleKeyDown}
        onPointerCancel={handlePointerCancel}
        onPointerDown={handlePointerDown}
        onPointerMove={handlePointerMove}
        onPointerUp={handlePointerUp}
      >
        <svg
          className="board-svg"
          data-board-appearance={boardAppearance}
          data-placement-mode={placementChoices ? 'active' : undefined}
          viewBox={viewBox}
          role={placementChoices ? 'group' : 'img'}
          aria-label={placementChoices
            ? 'Game board. Select one of the highlighted legal settlement positions, then a connected highlighted road.'
            : undefined}
          aria-labelledby={placementChoices ? undefined : `${titleID} ${descriptionID}`}
          preserveAspectRatio="xMidYMid meet"
        >
          <title id={titleID}>
            Standard Catan board generated from seed {board.seed}
          </title>
          <desc id={descriptionID}>
            A Catan board with terrain hexes, number tokens, trade ports, and
            decorative waves in the surrounding sea.
          </desc>

          <defs>
            {isIllustrated && <BoardTerrainPatterns idPrefix={terrainPatternPrefix} />}
            <linearGradient id={seaGradientID} x1="0%" y1="0%" x2="100%" y2="100%">
              <stop offset="0%" stopColor="var(--board-sea-light)" />
              <stop offset="52%" stopColor="var(--board-sea)" />
              <stop offset="100%" stopColor="var(--board-sea-deep)" />
            </linearGradient>
            <pattern
              id={seaWavesID}
              width="72"
              height="54"
              patternUnits="userSpaceOnUse"
              patternTransform="rotate(-7)"
            >
              <path
                className="board-sea-wave"
                d="M-18 16 C-8 8 2 8 12 16 S32 24 42 16 S62 8 72 16 S92 24 102 16"
              />
              <path
                className="board-sea-wave board-sea-wave-secondary"
                d="M-18 43 C-8 35 2 35 12 43 S32 51 42 43 S62 35 72 43 S92 51 102 43"
              />
            </pattern>
          </defs>

          <g className="board-sea-layer" aria-hidden="true" pointerEvents="none">
            <rect
              className="board-svg-background"
              x={layout.bounds.x}
              y={layout.bounds.y}
              width={layout.bounds.width}
              height={layout.bounds.height}
              rx="18"
              fill={`url(#${seaGradientID})`}
            />
            <rect
              className="board-sea-wave-field"
              x={layout.bounds.x}
              y={layout.bounds.y}
              width={layout.bounds.width}
              height={layout.bounds.height}
              rx="18"
              fill={`url(#${seaWavesID})`}
            />
            <path className="board-coastline-shallows" d={coastline} />
            {isIllustrated && (
              <>
                <path className="board-coastline-foam" d={coastline} />
                <path className="board-coastline-sand" d={coastline} />
              </>
            )}
          </g>

          <g className="board-hex-layer">
            {board.hexes.map((hex) => renderHex(
              hex,
              layout,
              isIllustrated ? terrainPatternPrefix : undefined,
            ))}
          </g>

          <g className="board-edge-layer" aria-hidden="true">
            {board.edges.map((edge) => renderEdge(edge, layout.vertexPoints))}
          </g>

          <g className="board-port-layer">
            {board.ports.map((port) => renderPort(port, board, layout, isIllustrated))}
          </g>

          <g className="board-setup-road-layer">
            {renderSetupRoads(board, layout, playerStructures)}
          </g>

          <g className="board-setup-settlement-layer">
            {renderSetupSettlements(layout, playerStructures)}
          </g>

          <g className="board-setup-city-layer">
            {renderSetupCities(layout, playerStructures)}
          </g>

          {placementChoices && (
            <g className="board-placement-choice-layer">
              {renderPlacementChoices(board, layout, placementChoices)}
            </g>
          )}
        </svg>
        {toolbar}
      </div>

      <BoardHelp />
    </div>
  )
}

function leastOccupiedPlacementCorner(
  board: BoardData,
  layout: BoardLayout,
  choices: BoardPlacementChoices,
): BoardOverlayCorner {
  const counts: Record<BoardOverlayCorner, number> = {
    'top-left': 0,
    'top-right': 0,
    'bottom-left': 0,
    'bottom-right': 0,
  }
  const boardCenter = layout.boardCenter
  const addCandidate = (point: ScreenPoint) => {
    const vertical = point.y <= boardCenter.y ? 'top' : 'bottom'
    const horizontal = point.x <= boardCenter.x ? 'left' : 'right'
    const corner = `${vertical}-${horizontal}` as BoardOverlayCorner
    counts[corner] += 1
  }
  const settlementVertexIDs = new Set(
    choices.options.map((option) => option.settlement_vertex_id),
  )

  for (const vertexID of settlementVertexIDs) {
    const point = layout.vertexPoints.get(vertexID)

    if (point) {
      addCandidate(point)
    }
  }

  const roadEdgeIDs = new Set(choices.selectedSettlementVertexID === null
    ? []
    : choices.options
        .filter((option) => option.settlement_vertex_id === choices.selectedSettlementVertexID)
        .map((option) => option.road_edge_id))

  for (const edgeID of roadEdgeIDs) {
    const edge = board.edges.find((candidate) => candidate.id === edgeID)
    const points = edge ? edgePoints(edge, layout.vertexPoints) : null

    if (points) {
      addCandidate({
        x: (points[0].x + points[1].x) / 2,
        y: (points[0].y + points[1].y) / 2,
      })
    }
  }

  return (Object.keys(counts) as BoardOverlayCorner[])
    .sort((left, right) => counts[left] - counts[right])[0] ?? 'top-left'
}

function renderPlacementChoices(
  board: BoardData,
  layout: BoardLayout,
  choices: BoardPlacementChoices,
) {
  const settlementVertexIDs = [...new Set(
    choices.options.map((option) => option.settlement_vertex_id),
  )]
  const roadEdgeIDs = choices.selectedSettlementVertexID === null
    ? []
    : [...new Set(choices.options
        .filter((option) => option.settlement_vertex_id === choices.selectedSettlementVertexID)
        .map((option) => option.road_edge_id))]

  return [
    ...settlementVertexIDs.flatMap((settlementVertexID) => {
      const point = layout.vertexPoints.get(settlementVertexID)

      if (!point) {
        return []
      }

      const isSelected = choices.selectedSettlementVertexID === settlementVertexID
      const isAlternative = choices.selectedSettlementVertexID !== null && !isSelected

      return [
        <g
          className={`board-placement-settlement${isSelected ? ' board-placement-choice-selected' : ''}${isAlternative ? ' board-placement-choice-muted' : ''}`}
          data-board-interactive="true"
          data-board-placement-settlement-id={settlementVertexID}
          aria-label={`Select legal settlement position ${settlementVertexID}`}
          aria-pressed={isSelected}
          key={`settlement-${settlementVertexID}`}
          role="button"
          tabIndex={0}
          transform={`translate(${point.x} ${point.y})`}
          onClick={() => choices.onSelectSettlement(settlementVertexID)}
          onKeyDown={(event) => activateBoardChoice(event, () =>
            choices.onSelectSettlement(settlementVertexID))}
        >
          <title>Legal settlement position</title>
          <circle className="board-placement-settlement-target" r="13" />
          <circle className="board-placement-settlement-core" r="7" />
        </g>,
      ]
    }),
    ...roadEdgeIDs.flatMap((roadEdgeID) => {
      const edge = board.edges.find((candidate) => candidate.id === roadEdgeID)
      const points = edge ? edgePoints(edge, layout.vertexPoints) : null

      if (!points) {
        return []
      }

      const isSelected = choices.selectedRoadEdgeID === roadEdgeID
      const isAlternative = choices.selectedRoadEdgeID !== null && !isSelected

      return [
        <g
          className={`board-placement-road${isSelected ? ' board-placement-choice-selected' : ''}${isAlternative ? ' board-placement-choice-muted' : ''}`}
          data-board-interactive="true"
          data-board-placement-road-id={roadEdgeID}
          aria-label={`Select legal road ${roadEdgeID} connected to the selected settlement`}
          aria-pressed={isSelected}
          key={`road-${roadEdgeID}`}
          role="button"
          tabIndex={0}
          onClick={() => choices.onSelectRoad(roadEdgeID)}
          onKeyDown={(event) => activateBoardChoice(event, () =>
            choices.onSelectRoad(roadEdgeID))}
        >
          <title>Legal road connected to selected settlement</title>
          <line
            className="board-placement-road-target"
            x1={points[0].x}
            y1={points[0].y}
            x2={points[1].x}
            y2={points[1].y}
          />
          <line
            className="board-placement-road-core"
            x1={points[0].x}
            y1={points[0].y}
            x2={points[1].x}
            y2={points[1].y}
          />
        </g>,
      ]
    }),
  ]
}

function activateBoardChoice(
  event: ReactKeyboardEvent<SVGGElement>,
  selectChoice: () => void,
): void {
  if (event.key !== 'Enter' && event.key !== ' ') {
    return
  }

  event.preventDefault()
  event.stopPropagation()
  selectChoice()
}

export function BoardHelp() {
  const { boardAppearance } = useSettings()

  return (
    <>
      <div
        className="board-legend"
        data-board-appearance={boardAppearance}
        aria-label="Terrain and resource guide"
        role="list"
      >
        {TERRAIN_LEGEND.map((terrain) => (
          <span className="board-legend-item" key={terrain} role="listitem">
            <span
              className={`board-legend-swatch board-legend-swatch-${terrain}`}
              style={boardAppearance === 'illustrated'
                ? { backgroundImage: `url(${terrainAtlas})` }
                : undefined}
              aria-hidden="true"
            />
            <span className="board-legend-symbol" aria-hidden="true">
              {TERRAIN_PRESENTATION[terrain].symbol}
            </span>
            <span className="board-legend-copy">
              <strong>{TERRAIN_LABELS[terrain]}</strong>
              <small>
                {TERRAIN_PRESENTATION[terrain].resourceType
                  ? RESOURCE_LABELS[TERRAIN_PRESENTATION[terrain].resourceType as ResourceType]
                  : 'No production'}
              </small>
            </span>
          </span>
        ))}
      </div>

      <p className="board-renderer-note">
        Number tokens show production rolls. Resource symbols identify output;
        coastal markers show trade rates.
      </p>
    </>
  )
}

function createLayout(board: BoardData): BoardLayout {
  const vertexPoints = new Map(
    board.vertices.map((vertex) => [vertex.id, toScreenPoint(vertex.x, vertex.y)]),
  )
  const hexCenters = new Map(
    board.hexes.map((hex) => [hex.id, axialCenter(hex.q, hex.r)]),
  )
  const points = [...vertexPoints.values(), ...hexCenters.values()]
  const minX = Math.min(...points.map((point) => point.x))
  const maxX = Math.max(...points.map((point) => point.x))
  const minY = Math.min(...points.map((point) => point.y))
  const maxY = Math.max(...points.map((point) => point.y))
  const bounds = {
    x: minX - VIEWBOX_PADDING,
    y: minY - VIEWBOX_PADDING,
    width: maxX - minX + VIEWBOX_PADDING * 2,
    height: maxY - minY + VIEWBOX_PADDING * 2,
  }

  return {
    boardCenter: {
      x: (minX + maxX) / 2,
      y: (minY + maxY) / 2,
    },
    bounds,
    hexCenters,
    vertexPoints,
    viewBox: `${bounds.x} ${bounds.y} ${bounds.width} ${bounds.height}`,
  }
}

function toScreenPoint(x: number, y: number): ScreenPoint {
  return {
    x: x * HEX_RADIUS * LATTICE_X_SCALE,
    y: y * HEX_RADIUS * LATTICE_Y_SCALE,
  }
}

function axialCenter(q: number, r: number): ScreenPoint {
  return toScreenPoint(2 * q + r, 3 * r)
}

function coastlinePath(
  board: BoardData,
  vertexPoints: Map<string, ScreenPoint>,
): string {
  const edges = new Map<string, { vertexIDs: [string, string]; count: number }>()

  for (const hex of board.hexes) {
    hex.vertex_ids.forEach((vertexID, index) => {
      const nextVertexID = hex.vertex_ids[(index + 1) % hex.vertex_ids.length]

      if (!nextVertexID) {
        return
      }

      const key = [vertexID, nextVertexID].sort().join('\u0000')
      const existing = edges.get(key)

      if (existing) {
        existing.count += 1
        return
      }

      edges.set(key, { vertexIDs: [vertexID, nextVertexID], count: 1 })
    })
  }

  return [...edges.values()]
    .filter((edge) => edge.count === 1)
    .flatMap(({ vertexIDs }) => {
      const first = vertexPoints.get(vertexIDs[0])
      const second = vertexPoints.get(vertexIDs[1])

      return first && second
        ? [`M ${first.x} ${first.y} L ${second.x} ${second.y}`]
        : []
    })
    .join(' ')
}

function renderHex(hex: BoardHex, layout: BoardLayout, terrainPatternPrefix?: string) {
  const center = layout.hexCenters.get(hex.id)
  const points = hex.vertex_ids
    .map((vertexID) => layout.vertexPoints.get(vertexID))
    .filter((point): point is ScreenPoint => point !== undefined)

  if (!center || points.length !== 6) {
    return null
  }

  const hasNumberToken = hex.number_token !== null
  const isHighProbability = hex.number_token === 6 || hex.number_token === 8
  const terrainLabel = TERRAIN_LABELS[hex.terrain]
  const terrainPresentation = TERRAIN_PRESENTATION[hex.terrain]
  const resourceLabel = terrainPresentation.resourceType
    ? RESOURCE_LABELS[terrainPresentation.resourceType]
    : terrainLabel
  const tokenLabel = hasNumberToken
    ? `, number token ${hex.number_token}`
    : ', no number token'
  const labelWidth = resourceLabel.length * 4 + 20
  const labelY = center.y + (hasNumberToken ? 15 : 7)

  return (
    <g className={`board-hex-group board-hex-group-${hex.terrain}`} key={hex.id}>
      <title>
        {terrainLabel} hex at {hex.q}, {hex.r}
        {tokenLabel}
      </title>
      <polygon
        className={`board-hex board-hex-${hex.terrain}`}
        data-hex-id={hex.id}
        style={terrainPatternPrefix
          ? { fill: `url(#${terrainPatternPrefix}-${hex.terrain})` }
          : undefined}
        points={pointsToAttribute(points)}
      />
      {terrainPatternPrefix && (
        <rect
          className="board-label-backing"
          x={center.x - labelWidth / 2}
          y={labelY}
          width={labelWidth}
          height="12"
          rx="6"
        />
      )}
      <g
        className="board-resource-marker"
        transform={terrainPatternPrefix
          ? `translate(${center.x - labelWidth / 2 + 7} ${labelY + 6})`
          : `translate(${center.x} ${center.y + (hasNumberToken ? -27 : -7)})`}
      >
        <title>
          {terrainPresentation.resourceType
            ? `${resourceLabel} resource from ${terrainLabel}`
            : `${terrainLabel}, no resource production`}
        </title>
        <text
          className="board-resource-symbol"
          textAnchor="middle"
          y={terrainPatternPrefix ? 3 : 5}
        >
          {terrainPresentation.symbol}
        </text>
      </g>
      {hasNumberToken && (
        <g
          className={`number-token${isHighProbability ? ' number-token-red' : ''}`}
          transform={`translate(${center.x} ${center.y - (terrainPatternPrefix ? 8 : 0)})`}
        >
          <circle className="number-token-disc" r="14" />
          <text className="number-token-value" textAnchor="middle" y="5">
            {hex.number_token}
          </text>
          {isHighProbability && (
            <circle className="number-token-pip" cy={terrainPatternPrefix ? 18 : 20} r="1.7" />
          )}
        </g>
      )}
      <text
        className="board-hex-label"
        x={center.x + (terrainPatternPrefix ? 4 : 0)}
        y={terrainPatternPrefix ? labelY + 8.5 : center.y + (hasNumberToken ? 29 : 16)}
        textAnchor="middle"
      >
        {resourceLabel}
      </text>
    </g>
  )
}

function renderEdge(
  edge: BoardEdge,
  vertexPoints: Map<string, ScreenPoint>,
) {
  const points = edgePoints(edge, vertexPoints)

  if (!points) {
    return null
  }

  return (
    <line
      className="board-edge"
      data-edge-id={edge.id}
      key={edge.id}
      x1={points[0].x}
      y1={points[0].y}
      x2={points[1].x}
      y2={points[1].y}
    />
  )
}

function renderPort(
  port: BoardPort,
  board: BoardData,
  layout: BoardLayout,
  isIllustrated: boolean,
) {
  const edge = board.edges.find((candidate) => candidate.id === port.edge_id)
  const points = edge ? edgePoints(edge, layout.vertexPoints) : null

  if (!points) {
    return null
  }

  const midpoint = {
    x: (points[0].x + points[1].x) / 2,
    y: (points[0].y + points[1].y) / 2,
  }
  const direction = {
    x: midpoint.x - layout.boardCenter.x,
    y: midpoint.y - layout.boardCenter.y,
  }
  const distance = Math.hypot(direction.x, direction.y) || 1
  const marker = {
    x: midpoint.x + (direction.x / distance) * PORT_OFFSET,
    y: midpoint.y + (direction.y / distance) * PORT_OFFSET,
  }
  const label = port.resource_type
    ? `${port.trade_ratio}:1 ${RESOURCE_SYMBOLS[port.resource_type]} ${RESOURCE_LABELS[port.resource_type]}`
    : `${port.trade_ratio}:1 Generic`
  const resourceLabel = port.resource_type ? RESOURCE_LABELS[port.resource_type] : 'Any'
  const labelWidth = isIllustrated
    ? Math.max(24, resourceLabel.length * 3.4 + 10)
    : Math.max(42, label.length * 6.3 + 18)

  return (
    <g className="board-port" data-port-id={port.id} key={port.id}>
      <title>
        {port.resource_type
          ? `${RESOURCE_LABELS[port.resource_type]} port, trade ratio ${port.trade_ratio} to 1`
          : `Generic port, trade ratio ${port.trade_ratio} to 1`}
      </title>
      <line
        className="board-port-connector"
        x1={midpoint.x}
        y1={midpoint.y}
        x2={marker.x}
        y2={marker.y}
      />
      <rect
        className="board-port-badge"
        x={marker.x - labelWidth / 2}
        y={marker.y - 11}
        width={labelWidth}
        height="22"
        rx="7"
      />
      <text
        className="board-port-label"
        x={marker.x}
        y={marker.y + (isIllustrated ? -1 : 4)}
        textAnchor="middle"
      >
        {isIllustrated ? (
          <>
            <tspan x={marker.x}>{port.trade_ratio}:1</tspan>
            <tspan className="board-port-resource" x={marker.x} dy="8">
              {resourceLabel}
            </tspan>
          </>
        ) : label}
      </text>
    </g>
  )
}

function renderSetupRoads(
  board: BoardData,
  layout: BoardLayout,
  playerStructures: BoardPlayerStructures[],
) {
  return playerStructures.flatMap((player) => player.roadEdgeIDs.flatMap((edgeID) => {
    const edge = board.edges.find((candidate) => candidate.id === edgeID)
    const points = edge ? edgePoints(edge, layout.vertexPoints) : null

    if (!points) {
      return []
    }

    return [
      <g
        className={`board-setup-road-owner board-piece-${player.color}${player.recentRoadEdgeIDs?.includes(edgeID) ? ' board-setup-piece-reveal' : ''}`}
        data-board-road-edge-id={edgeID}
        data-seat-number={player.seatNumber}
        key={`${player.seatNumber}-${edgeID}`}
      >
        <title>{player.ownerLabel} road</title>
        <line
          className="board-setup-road-shadow"
          x1={points[0].x}
          y1={points[0].y}
          x2={points[1].x}
          y2={points[1].y}
        />
        <line
          className="board-setup-road-outline"
          x1={points[0].x}
          y1={points[0].y}
          x2={points[1].x}
          y2={points[1].y}
        />
        <line
          className="board-setup-road"
          x1={points[0].x}
          y1={points[0].y}
          x2={points[1].x}
          y2={points[1].y}
        />
        <line
          className="board-setup-road-grain"
          x1={points[0].x}
          y1={points[0].y}
          x2={points[1].x}
          y2={points[1].y}
        />
      </g>,
    ]
  }))
}

function renderSetupSettlements(
  layout: BoardLayout,
  playerStructures: BoardPlayerStructures[],
) {
  return playerStructures.flatMap((player) => player.settlementVertexIDs.flatMap((vertexID) => {
    const point = layout.vertexPoints.get(vertexID)

    if (!point) {
      return []
    }

    return [
      <g
        className={`board-setup-settlement-owner board-piece-${player.color}${player.recentSettlementVertexIDs?.includes(vertexID) ? ' board-setup-piece-reveal' : ''}`}
        data-board-settlement-id={vertexID}
        data-seat-number={player.seatNumber}
        key={`${player.seatNumber}-${vertexID}`}
        transform={`translate(${point.x} ${point.y})`}
      >
        <title>{player.ownerLabel} settlement</title>
        <g className="board-setup-settlement-artwork" transform="scale(1.2)">
          <path className="board-setup-settlement-shadow" d={SETTLEMENT_SHAPE_PATH} />
          <path className="board-setup-settlement-outline" d={SETTLEMENT_SHAPE_PATH} />
          <path className="board-setup-settlement" d={SETTLEMENT_SHAPE_PATH} />
          <path className="board-setup-settlement-side" d="M0-1.5L6.5-1.5V5.5H0Z" />
          <path className="board-setup-settlement-roof-detail" d="M-4.7-2.4L0-6.1L4.7-2.4" />
          <rect className="board-setup-settlement-window" x="2.2" y="0.1" width="1.8" height="1.8" rx="0.35" />
          <rect className="board-setup-settlement-door" x="-1.5" y="2" width="3" height="3.5" rx="0.5" />
        </g>
      </g>,
    ]
  }))
}

function renderSetupCities(
  layout: BoardLayout,
  playerStructures: BoardPlayerStructures[],
) {
  return playerStructures.flatMap((player) => player.cityVertexIDs.flatMap((vertexID) => {
    const point = layout.vertexPoints.get(vertexID)

    if (!point) {
      return []
    }

    return [
      <g
        className={`board-setup-city-owner board-piece-${player.color}`}
        data-board-city-id={vertexID}
        data-seat-number={player.seatNumber}
        key={`${player.seatNumber}-${vertexID}`}
        transform={`translate(${point.x} ${point.y})`}
      >
        <title>{player.ownerLabel} city</title>
        <g className="board-setup-city-artwork" transform="scale(1.2)">
          <path className="board-setup-city-shadow" d={CITY_SHAPE_PATH} />
          <path className="board-setup-city-outline" d={CITY_SHAPE_PATH} />
          <path className="board-setup-city" d={CITY_SHAPE_PATH} />
          <path className="board-setup-city-divider" d="M0-1.5V5.5" />
          <rect className="board-setup-city-window" x="-4.8" y="0" width="1.8" height="2" rx="0.35" />
          <rect className="board-setup-city-window" x="3" y="0" width="1.8" height="2" rx="0.35" />
        </g>
      </g>,
    ]
  }))
}

function edgePoints(
  edge: BoardEdge,
  vertexPoints: Map<string, ScreenPoint>,
): EdgePoints | null {
  const first = vertexPoints.get(edge.vertex_ids[0])
  const second = vertexPoints.get(edge.vertex_ids[1])

  return first && second ? [first, second] : null
}

function pointsToAttribute(points: ScreenPoint[]): string {
  return points.map((point) => `${point.x},${point.y}`).join(' ')
}
