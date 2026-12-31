import { useCallback, useEffect, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { ArrowLeft, Pencil, Search } from "lucide-react";
import { toast } from "sonner";
import { ActorService, type ActorDetail, type ActorItem } from "../../bindings/magpie/internal/app";
import { Button } from "../components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "../components/ui/dialog";
import { Input, Textarea } from "../components/ui/input";
import { GallerySkeleton, PageLoading } from "../components/ui/loading";
import { useDebouncedValue } from "../hooks/useDebouncedValue";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../components/ui/select";
import { TagInput } from "../components/ui/tag-input";

function genderLabel(gender?: string): string {
  if (gender === "female") return "女";
  if (gender === "male") return "男";
  return "";
}

export default function ActorsPage() {
  const navigate = useNavigate();
  const { id } = useParams<{ id?: string }>();
  const actorId = id ? Number(id) : 0;

  const [actors, setActors] = useState<ActorItem[]>([]);
  const [keyword, setKeyword] = useState("");
  const debouncedKeyword = useDebouncedValue(keyword, 200);
  const [loading, setLoading] = useState(false);

  const [detail, setDetail] = useState<ActorDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);

  const [editOpen, setEditOpen] = useState(false);
  const [editName, setEditName] = useState("");
  const [editGender, setEditGender] = useState("unknown");
  const [editBirthday, setEditBirthday] = useState("");
  const [editOverview, setEditOverview] = useState("");
  const [editAliases, setEditAliases] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);

  const [mergeTargetId, setMergeTargetId] = useState<number>(0);
  const [deleteTarget, setDeleteTarget] = useState<ActorItem | null>(null);

  const loadActors = useCallback(async (kw: string) => {
    setLoading(true);
    try {
      const list = await ActorService.List(kw);
      setActors(list ?? []);
    } catch (err) {
      toast.error(`加载失败: ${String(err)}`);
    } finally {
      setLoading(false);
    }
  }, []);

  const loadDetail = useCallback(async (targetId: number) => {
    if (!Number.isFinite(targetId) || targetId <= 0) {
      setDetail(null);
      return;
    }
    setDetailLoading(true);
    try {
      const res = await ActorService.GetByID(targetId);
      setDetail(res ?? null);
    } catch (err) {
      toast.error(`加载失败: ${String(err)}`);
      setDetail(null);
    } finally {
      setDetailLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadActors(debouncedKeyword);
  }, [debouncedKeyword, loadActors]);

  useEffect(() => {
    if (actorId > 0) {
      void loadDetail(actorId);
    } else {
      setDetail(null);
    }
  }, [actorId, loadDetail]);

  const openEditDialog = () => {
    if (!detail) return;
    setEditName(detail.actor.name);
    setEditGender(detail.actor.gender || "unknown");
    setEditBirthday(detail.actor.birthday || "");
    setEditOverview(detail.actor.overview || "");
    setEditAliases(detail.actor.aliases ?? []);
    setMergeTargetId(0);
    setEditOpen(true);
  };

  const handleSave = async () => {
    if (!detail) return;
    setSaving(true);
    try {
      const updated = await ActorService.Update(detail.actor.id, {
        name: editName,
        gender: editGender,
        birthday: editBirthday,
        overview: editOverview,
        aliases: editAliases,
      });
      if (updated) {
        setDetail(updated);
        setEditOpen(false);
        toast.success("已保存");
        await loadActors(keyword);
      }
    } catch (err) {
      toast.error(`保存失败: ${String(err)}`);
    } finally {
      setSaving(false);
    }
  };

  const handleMerge = async () => {
    if (!detail || !mergeTargetId) return;
    try {
      const merged = await ActorService.Merge(detail.actor.id, mergeTargetId);
      if (merged) {
        toast.success(`已合并至 ${merged.actor.name}`);
        setEditOpen(false);
        await loadActors(keyword);
        navigate(`/actors/${merged.actor.id}`, { replace: true });
      }
    } catch (err) {
      toast.error(`合并失败: ${String(err)}`);
    }
  };

  const confirmDelete = async () => {
    if (!deleteTarget) return;
    try {
      await ActorService.Delete(deleteTarget.id);
      toast.success(`已删除 ${deleteTarget.name}`);
      const deletedCurrent = actorId === deleteTarget.id;
      setDeleteTarget(null);
      await loadActors(keyword);
      if (deletedCurrent) {
        navigate("/actors");
      }
    } catch (err) {
      toast.error(`删除失败: ${String(err)}`);
    }
  };

  // Detail View: /actors/:id
  if (actorId > 0) {
    if (detailLoading && !detail) {
      return <PageLoading label="加载演员档案..." />;
    }
    if (!detail) {
      return (
        <div className="py-28 text-center">
          <p className="font-serif text-xl text-foreground">未找到演员档案</p>
          <button
            type="button"
            onClick={() => navigate("/actors")}
            className="mt-4 text-sm text-accent hover:underline cursor-pointer"
          >
            ← 返回演员
          </button>
        </div>
      );
    }

    const actor = detail.actor;
    const films = detail.films ?? [];
    const gLabel = genderLabel(actor.gender);

    return (
      <div>
        <div className="border-b border-border pb-8">
          <button
            type="button"
            onClick={() => navigate("/actors")}
            className="mb-5 inline-flex items-center gap-1.5 text-xs text-muted-foreground transition-colors hover:text-foreground cursor-pointer"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            演员
          </button>

          <div className="flex flex-col gap-6 sm:flex-row sm:items-end sm:justify-between">
            <div className="flex items-start gap-4 sm:gap-6">
              <div className="w-24 shrink-0 overflow-hidden rounded-lg border border-border bg-surface aspect-[3/4] sm:w-36">
                {actor.avatarLocalUrl ? (
                  <img
                    src={actor.avatarLocalUrl}
                    alt={actor.name}
                    className="h-full w-full object-cover object-top"
                  />
                ) : (
                  <div className="flex h-full w-full items-center justify-center font-serif text-4xl text-muted-foreground/60">
                    {actor.name.slice(0, 1)}
                  </div>
                )}
              </div>

              <div className="space-y-2.5 pt-1">
                <div className="flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-xs text-muted-foreground">
                  <span>{actor.filmCount} 部作品</span>
                  {gLabel && (
                    <>
                      <span className="text-border-strong">/</span>
                      <span>{gLabel}</span>
                    </>
                  )}
                  {actor.birthday && (
                    <>
                      <span className="text-border-strong">/</span>
                      <span>{actor.birthday}</span>
                    </>
                  )}
                </div>
                <h1 className="font-serif text-3xl font-normal tracking-tight text-foreground sm:text-4xl">
                  {actor.name}
                </h1>
                {(actor.aliases ?? []).length > 0 && (
                  <div className="flex flex-wrap gap-1.5 pt-0.5">
                    {(actor.aliases ?? []).map((alias) => (
                      <span
                        key={alias}
                        className="rounded-full border border-border bg-surface px-2.5 py-0.5 text-xs text-muted-foreground"
                      >
                        {alias}
                      </span>
                    ))}
                  </div>
                )}
                {actor.overview && (
                  <p className="max-w-2xl pt-1 text-sm leading-relaxed text-foreground/85">
                    {actor.overview}
                  </p>
                )}
              </div>
            </div>

            <div className="flex shrink-0 items-center gap-2">
              <Button variant="outline" size="sm" onClick={openEditDialog}>
                <Pencil className="h-3.5 w-3.5" />
                编辑档案
              </Button>
              <Button
                variant="ghost"
                size="sm"
                className="hover:text-destructive"
                onClick={() => setDeleteTarget(actor)}
              >
                删除
              </Button>
            </div>
          </div>
        </div>

        {/* Filmography Grid */}
        <section className="pt-8">
          <div className="mb-5 flex items-baseline gap-3">
            <h2 className="font-serif text-xl font-normal text-foreground">参演作品</h2>
            <span className="font-mono text-xs text-muted-foreground">{films.length}</span>
          </div>

          {films.length === 0 ? (
            <div className="py-20 text-center text-sm text-muted-foreground">暂无关联作品</div>
          ) : (
            <div className="grid grid-cols-2 gap-6 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5">
              {films.map((film) => {
                const cover = film.posterLocalUrl || film.thumbLocalUrl;
                return (
                  <button
                    key={film.id}
                    type="button"
                    onClick={() => navigate(`/metadata/${film.id}`)}
                    className="group space-y-2.5 text-left cursor-pointer"
                  >
                    <div className="overflow-hidden rounded-lg border border-border bg-surface aspect-[3/4]">
                      {cover ? (
                        <img
                          src={cover}
                          alt={film.number}
                          className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.03]"
                        />
                      ) : (
                        <div className="flex h-full w-full items-center justify-center font-mono text-xs text-muted-foreground">
                          {film.number}
                        </div>
                      )}
                    </div>
                    <div className="space-y-0.5">
                      <div className="flex items-center justify-between gap-2 font-mono text-[11px]">
                        <span className="font-medium text-accent">{film.number}</span>
                        {film.releaseDate && (
                          <span className="text-muted-foreground">{film.releaseDate}</span>
                        )}
                      </div>
                      <div className="truncate text-xs text-foreground group-hover:text-accent transition-colors">
                        {film.title || film.number}
                      </div>
                    </div>
                  </button>
                );
              })}
            </div>
          )}
        </section>

        {/* Edit / Merge Dialog */}
        <Dialog open={editOpen} onOpenChange={setEditOpen}>
          <DialogContent className="max-w-2xl">
            <DialogHeader>
              <DialogTitle>编辑档案 · {actor.name}</DialogTitle>
            </DialogHeader>

            <div className="space-y-5">
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
                <div>
                  <label className="mb-1.5 block text-xs text-muted-foreground">展示名</label>
                  <Input value={editName} onChange={(e) => setEditName(e.target.value)} />
                </div>
                <div>
                  <label className="mb-1.5 block text-xs text-muted-foreground">性别</label>
                  <Select value={editGender} onValueChange={setEditGender}>
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="unknown">未知</SelectItem>
                      <SelectItem value="female">女</SelectItem>
                      <SelectItem value="male">男</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div>
                  <label className="mb-1.5 block text-xs text-muted-foreground">生日</label>
                  <Input
                    value={editBirthday}
                    onChange={(e) => setEditBirthday(e.target.value)}
                    placeholder="YYYY-MM-DD"
                    className="font-mono"
                  />
                </div>
              </div>

              <div>
                <label className="mb-1.5 block text-xs text-muted-foreground">别名</label>
                <TagInput value={editAliases} onChange={setEditAliases} />
              </div>

              <div>
                <label className="mb-1.5 block text-xs text-muted-foreground">简介</label>
                <Textarea
                  rows={3}
                  value={editOverview}
                  onChange={(e) => setEditOverview(e.target.value)}
                />
              </div>

              <div className="border-t border-border pt-4">
                <label className="mb-1.5 block text-xs text-muted-foreground">
                  合并重复演员（将当前演员及别名并入目标）
                </label>
                <div className="flex items-center gap-2.5">
                  <Select
                    value={String(mergeTargetId)}
                    onValueChange={(value) => setMergeTargetId(Number(value))}
                  >
                    <SelectTrigger className="flex-1">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="0">选择目标演员...</SelectItem>
                      {actors
                        .filter((a) => a.id !== actor.id)
                        .map((a) => (
                          <SelectItem key={a.id} value={String(a.id)}>
                            {a.name} ({a.filmCount} 部)
                          </SelectItem>
                        ))}
                    </SelectContent>
                  </Select>
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={!mergeTargetId}
                    onClick={() => void handleMerge()}
                  >
                    合并
                  </Button>
                </div>
              </div>
            </div>

            <DialogFooter>
              <Button variant="outline" onClick={() => setEditOpen(false)}>
                取消
              </Button>
              <Button onClick={() => void handleSave()} disabled={saving}>
                {saving ? "保存中..." : "保存"}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        {/* Delete Confirm */}
        <Dialog open={deleteTarget !== null} onOpenChange={(o) => !o && setDeleteTarget(null)}>
          <DialogContent className="max-w-md">
            <DialogHeader>
              <DialogTitle>删除 {deleteTarget?.name}</DialogTitle>
              <DialogDescription>删除演员实体及其别名，不会删除关联影片。</DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button variant="outline" onClick={() => setDeleteTarget(null)}>
                取消
              </Button>
              <Button variant="destructive" onClick={() => void confirmDelete()}>
                删除
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </div>
    );
  }

  // List View: /actors (Card Gallery)
  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-6">
        <div className="flex items-baseline gap-4 sm:gap-5">
          <h1 className="font-serif text-3xl sm:text-4xl font-normal tracking-tight text-foreground">
            演员
          </h1>
          <span className="font-mono text-xs text-muted-foreground tabular-nums">
            {actors.length} 位
          </span>
        </div>

        <div className="relative w-full sm:w-64">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
          <input
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") void loadActors(keyword);
            }}
            placeholder="检索姓名或别名..."
            className="h-9 w-full rounded-full border border-border bg-transparent pl-9 pr-4 text-sm text-foreground outline-none transition-colors placeholder:text-muted-foreground/60 focus:border-foreground focus:bg-card"
          />
        </div>
      </div>

      <div className="mt-8">
        {loading && actors.length === 0 ? (
          <GallerySkeleton count={10} />
        ) : actors.length === 0 ? (
          <div className="py-28 text-center font-serif text-xl text-muted-foreground">
            {keyword.trim() ? "无匹配演员" : "尚无演员档案"}
          </div>
        ) : (
          <div
            className={
              loading
                ? "grid grid-cols-2 gap-6 opacity-60 transition-opacity sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5"
                : "grid grid-cols-2 gap-6 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5"
            }
          >
            {actors.map((a) => (
              <button
                key={a.id}
                type="button"
                onClick={() => navigate(`/actors/${a.id}`)}
                className="group space-y-2.5 text-left cursor-pointer"
              >
                <div className="overflow-hidden rounded-lg border border-border bg-surface aspect-[3/4]">
                  {a.avatarLocalUrl ? (
                    <img
                      src={a.avatarLocalUrl}
                      alt={a.name}
                      className="h-full w-full object-cover object-top transition-transform duration-300 group-hover:scale-[1.03]"
                    />
                  ) : (
                    <div className="flex h-full w-full items-center justify-center font-serif text-4xl text-muted-foreground/50">
                      {a.name.slice(0, 1)}
                    </div>
                  )}
                </div>
                <div className="space-y-0.5">
                  <div className="truncate text-sm font-medium text-foreground transition-colors group-hover:text-accent">
                    {a.name}
                  </div>
                  <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
                    <span className="font-mono">{a.filmCount} 部作品</span>
                    {genderLabel(a.gender) && <span>{genderLabel(a.gender)}</span>}
                  </div>
                  {(a.aliases ?? []).length > 0 && (
                    <div className="truncate text-[11px] text-muted-foreground/80">
                      {(a.aliases ?? []).join(" / ")}
                    </div>
                  )}
                </div>
              </button>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
