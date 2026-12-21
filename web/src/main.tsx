import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { Player, type PlayerRef } from "@remotion/player";
import {
  ReactFlow, Background, Controls, MiniMap, Handle, Position,
  addEdge, useNodesState, useEdgesState,
  type Node, type Edge, type Connection,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { ShortFlowVideo } from "../../workers/remotion/src/ShortFlowVideo";
import { buildTimeline, FPS, HEIGHT, WIDTH } from "../../workers/remotion/src/timing";
import type { ShortFlowProps } from "../../workers/remotion/src/types";
import "./style.css";

const TYPES = ["topic","script","scenes","intonation","voice","visual","caption","gate","render","qc","export"];

type GNode = { id: string; type: string; label: string; x: number; y: number };
type GEdge = { from: string; to: string };
type Emotion = { label: string; tempo?: string; emphasis?: string[]; pauseAfterMs?: number };
type Project = {
  id: string;
  topic: string;
  scenes: Scene[];
  videoPath?: string;
  updatedAt?: string;
  logs?: Log[];
  settings?: { stylePack?: string; characterPack?: string; renderer?: string };
};
type Scene = {
  id: string;
  text: string;
  status: string;
  audioAsset?: string;
  durationSec?: number;
  emotion: Emotion;
};
type Log = { step: string; sceneId?: string; result: string; detail?: string };

async function api<T>(method: string, url: string, body?: unknown): Promise<T> {
  const r = await fetch(url, {
    method, headers: { "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
  const j = await r.json();
  if (!r.ok) throw new Error(j.error || String(r.status));
  return j as T;
}

function StageNode({ data }: { data: { label: string; type: string } }) {
  return (
    <div className="stage">
      <Handle type="target" position={Position.Left} />
      <b>{data.label}</b><span>{data.type}</span>
      <Handle type="source" position={Position.Right} />
    </div>
  );
}
const nodeTypes = { stage: StageNode };

function App() {
  const [projects, setProjects] = useState<Project[]>([]);
  const [pid, setPid] = useState("");
  const [project, setProject] = useState<Project | null>(null);
  const [nodes, setNodes, onNodesChange] = useNodesState<Node>([]);
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>([]);
  const [newType, setNewType] = useState("voice");
  const [msg, setMsg] = useState("");
  const [templates, setTemplates] = useState<{id:string;name:string}[]>([]);
  const [tab, setTab] = useState<"canvas"|"workbench">("canvas");
  const [previewMode, setPreviewMode] = useState<"player"|"video">("player");
  const [sel, setSel] = useState(0);
  const playerRef = useRef<PlayerRef>(null);

  const playerProps = useMemo<ShortFlowProps>(() => ({
    topic: project?.topic || "ShortFlow",
    settings: project?.settings,
    scenes: (project?.scenes || []).map((sc) => ({
      id: sc.id,
      text: sc.text,
      emotion: sc.emotion?.label || "mocking",
      tempo: sc.emotion?.tempo || "normal",
      duration: sc.durationSec || 0,
      pauseMs: sc.emotion?.pauseAfterMs ?? 200,
      audioSrc: sc.audioAsset && pid ? `/api/projects/${pid}/audio/${sc.id}` : undefined,
    })),
  }), [pid, project]);

  const timeline = useMemo(
    () => buildTimeline(playerProps.scenes, FPS),
    [playerProps.scenes]
  );

  const selectScene = (index: number) => {
    setSel(index);
    const target = timeline.items[index];
    if (target && playerRef.current) {
      playerRef.current.seekTo(target.startFrame);
    }
  };

  const load = useCallback(async (id: string) => {
    const g = await api<{ nodes: GNode[]; edges: GEdge[] }>("GET", `/api/projects/${id}/graph`);
    setNodes(g.nodes.map((n) => ({
      id: n.id, type: "stage", position: { x: n.x, y: n.y },
      data: { label: n.label || n.type, type: n.type },
    })));
    setEdges(g.edges.map((e, i) => ({ id: `e${i}-${e.from}-${e.to}`, source: e.from, target: e.to, animated: true })));
    setProject(await api<Project>("GET", `/api/projects/${id}`));
  }, [setNodes, setEdges]);

  useEffect(() => {
    api<{id:string;name:string}[]>("GET", "/api/templates").then(setTemplates).catch(() => {});
    api<Project[]>("GET", "/api/projects").then(async (ps) => {
      setProjects(ps);
      if (ps.length) { const id = ps[ps.length - 1].id; setPid(id); await load(id); }
    }).catch((e) => setMsg(String(e.message || e)));
  }, [load]);

  const graph = (): { nodes: GNode[]; edges: GEdge[] } => ({
    nodes: nodes.map((n) => ({
      id: n.id, type: String(n.data.type), label: String(n.data.label),
      x: n.position.x, y: n.position.y,
    })),
    edges: edges.map((e) => ({ from: e.source, to: e.target })),
  });

  const save = async () => { await api("PUT", `/api/projects/${pid}/graph`, graph()); setMsg("graph tersimpan"); };
  const run = async () => {
    try { await save(); setMsg("render…"); await api("POST", `/api/projects/${pid}/run`); setMsg("selesai"); }
    catch (e) { setMsg(String((e as Error).message)); }
    await load(pid);
  };

  return (
    <div className="app">
      <header>
        <b>⚡ ShortFlow</b>
        <button onClick={() => setTab("canvas")} className={tab==="canvas"?"primary":""}>Canvas</button>
        <button onClick={() => setTab("workbench")} className={tab==="workbench"?"primary":""}>Workbench</button>
        <select value={pid} onChange={async (e) => { setPid(e.target.value); await load(e.target.value); }}>
          {projects.map((p) => <option key={p.id} value={p.id}>{p.topic} ({p.scenes.length} scene)</option>)}
        </select>
        <select value={newType} onChange={(e) => setNewType(e.target.value)}>
          {TYPES.map((t) => <option key={t}>{t}</option>)}
        </select>
        <button onClick={() => setNodes((ns) => [...ns, {
          id: `n_${newType}_${Date.now() % 100000}`, type: "stage",
          position: { x: 120 + Math.random() * 300, y: 120 + Math.random() * 200 },
          data: { label: newType, type: newType },
        }])}>+ Node</button>
        <button onClick={() => save().catch((e) => setMsg(String(e.message)))}>Simpan graph</button>
        <button onClick={async () => { await api("POST", `/api/projects/${pid}/gate`, { approve: true }); setMsg("gate disetujui"); }}>Setujui gate</button>
        <button className="primary" onClick={run}>▶ Run</button>
        <select defaultValue="" onChange={async (e) => {
          if (!e.target.value) return;
          await api("POST", `/api/projects/${pid}/template`, { id: e.target.value });
          setMsg("template diterapkan"); await load(pid); e.target.value = "";
        }}>
          <option value="">Template…</option>
          {templates.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
        </select>
        <label className="filebtn">Import JSON
          <input type="file" accept=".json" hidden onChange={async (e) => {
            const f = e.target.files?.[0]; if (!f) return;
            try {
              const g = JSON.parse(await f.text()) as { nodes: GNode[]; edges: GEdge[] };
              await api("PUT", `/api/projects/${pid}/graph`, g);
              setMsg("workflow diimpor"); await load(pid);
            } catch (err) { setMsg(String((err as Error).message)); }
          }} />
        </label>
        <button onClick={() => {
          const a = document.createElement("a");
          a.href = URL.createObjectURL(new Blob([JSON.stringify(graph(), null, 2)], { type: "application/json" }));
          a.download = "shortflow-workflow.json"; a.click();
        }}>Export JSON</button>
        <span>{msg}</span>
      </header>
      {tab === "workbench" && project ? (
        <div className="wb">
          <div className="wbmain">
            <div className="wbpreview">
              <div className="wbpreview-bar">
                <button
                  onClick={() => setPreviewMode("player")}
                  className={previewMode === "player" ? "primary" : ""}
                >
                  Player (Live)
                </button>
                <button
                  onClick={() => setPreviewMode("video")}
                  className={previewMode === "video" ? "primary" : ""}
                >
                  MP4 Hasil Render
                </button>
                <span className="wbmeta">
                  1080×1920 · {FPS}fps · {(timeline.totalFrames / FPS).toFixed(1)}s
                </span>
              </div>
              <div className="wbstage">
                {previewMode === "player" ? (
                  <Player
                    ref={playerRef}
                    component={ShortFlowVideo}
                    inputProps={playerProps}
                    durationInFrames={timeline.totalFrames}
                    fps={FPS}
                    compositionWidth={WIDTH}
                    compositionHeight={HEIGHT}
                    controls
                    loop
                    clickToPlay
                    style={{ height: "100%", width: "auto", aspectRatio: "9 / 16", borderRadius: 10 }}
                  />
                ) : project.videoPath ? (
                  <video controls src={`/api/projects/${pid}/video?v=${encodeURIComponent(project.updatedAt || "1")}`} />
                ) : (
                  <p className="wbempty">Belum ada hasil render. Pilih renderer lalu klik Run.</p>
                )}
              </div>
            </div>
            <div className="wbtracks">
              {(["shot","caption","voice"] as const).map((track) => (
                <div className="wbtrack" key={track}><span>{track}</span>
                  <div className="wblane">
                    {project.scenes.map((sc, i) => (
                      <button key={sc.id} onClick={() => selectScene(i)}
                        className={"wbclip " + track + (i === sel ? " sel" : "")}
                        style={{ flexGrow: sc.durationSec || 3 }}
                        title={sc.text}>
                        {track === "shot" ? `S${i+1} ${sc.emotion.label}`
                          : track === "caption" ? sc.text
                          : `${sc.status} ${(sc.durationSec||0).toFixed(1)}s`}
                      </button>))}
                  </div>
                </div>))}
            </div>
          </div>
          <aside className="wbinspector">
            <h3>Inspector — Scene {sel+1}</h3>
            <label>Teks<textarea rows={4} value={project.scenes[sel]?.text || ""}
              onChange={(e) => setProject({ ...project, scenes: project.scenes.map((sc,i)=> i===sel?{...sc,text:e.target.value}:sc) })} /></label>
            <label>Emosi<select value={project.scenes[sel]?.emotion.label || "mocking"}
              onChange={(e) => setProject({ ...project, scenes: project.scenes.map((sc,i)=> i===sel?{...sc,emotion:{...sc.emotion,label:e.target.value}}:sc) })}>
              {["mocking","challenging","excited","warning","dismissive","serious"].map((x)=><option key={x}>{x}</option>)}
            </select></label>
            <label>Renderer<select value={project.settings?.renderer || "render2d"}
              onChange={async (e) => {
                const renderer = e.target.value;
                try {
                  const settings = await api<Project["settings"]>("POST", `/api/projects/${pid}/settings`, { renderer });
                  setProject({ ...project, settings });
                  setMsg(`renderer diubah ke ${renderer}`);
                } catch (err) { setMsg(String((err as Error).message)); }
              }}>
              <option value="remotion">Remotion (Editorial Motion)</option>
              <option value="render2d">Render2D (Pillow fallback)</option>
            </select></label>
            <p><small>Style: {project.settings?.stylePack || "-"} · Karakter: {project.settings?.characterPack || "-"} · Renderer: {project.settings?.renderer || "render2d"}</small></p>
            <button className="primary" onClick={async () => {
              await api("PUT", `/api/projects/${pid}`, { scenes: project.scenes });
              setMsg("scene tersimpan — Run untuk render ulang (cache per scene)");
            }}>Simpan scene</button>
            <div className="log">{(project.logs || []).slice(-8)
              .map((l) => `${l.step} ${l.sceneId || ""} ${l.result}`).join("\n")}</div>
          </aside>
        </div>
      ) : (
      <div className="wrap">
        <div className="board">
          <ReactFlow nodes={nodes} edges={edges} nodeTypes={nodeTypes}
            onNodesChange={onNodesChange} onEdgesChange={onEdgesChange}
            onConnect={(c: Connection) => setEdges((es) => addEdge({ ...c, animated: true }, es))}
            deleteKeyCode={["Backspace", "Delete"]} fitView colorMode="dark">
            <Background /><Controls /><MiniMap />
          </ReactFlow>
        </div>
        <aside>
          <h3>Scene</h3>
          {project?.scenes.map((s) => (
            <div className="scene" key={s.id}><em>{s.emotion.label}</em> {s.text}
              <br /><small>{s.status} {s.durationSec ? s.durationSec.toFixed(1) + "s" : ""}</small></div>
          ))}
          <h3>Hasil</h3>
          {project?.videoPath && <video controls src={`/api/projects/${pid}/video?v=${encodeURIComponent(project.updatedAt || "1")}`} />}
          <div className="log">{(project?.logs || []).slice(-12)
            .map((l) => `${l.step} ${l.sceneId || ""} ${l.result} ${l.detail || ""}`).join("\n")}</div>
        </aside>
      </div>
      )}
    </div>
  );
}

createRoot(document.getElementById("root")!).render(<React.StrictMode><App /></React.StrictMode>);
