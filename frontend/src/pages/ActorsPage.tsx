import { useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Search } from "lucide-react";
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
import { TableSkeleton } from "../components/ui/loading";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "../components/ui/table";
import { TagInput } from "../components/ui/tag-input";

export default function ActorsPage() {
  const navigate = useNavigate();

  const [actors, setActors] = useState<ActorItem[]>([]);
  const [keyword, setKeyword] = useState("");
  const [loading, setLoading] = useState(false);

  const [selected, setSelected] = useState<ActorDetail | null>(null);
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

  useEffect(() => {
    void loadActors("");
  }, [loadActors]);

  const openActor = async (id: number) => {
    try {
      const detail = await ActorService.GetByID(id);
      if (!detail) return;
      setSelected(detail);
      setEditName(detail.actor.name);
      setEditGender(detail.actor.gender || "unknown");
      setEditBirthday(detail.actor.birthday || "");
      setEditOverview(detail.actor.overview || "");
      setEditAliases(detail.actor.aliases ?? []);
      setMergeTargetId(0);
    } catch (err) {
      toast.error(`加载失败: ${String(err)}`);
    }
  };

  const handleSave = async () => {
    if (!selected) return;
    setSaving(true);
    try {
      const updated = await ActorService.Update(selected.actor.id, {
        name: editName,
        gender: editGender,
        birthday: editBirthday,
        overview: editOverview,
        aliases: editAliases,
      });
      if (updated) {
        setSelected(updated);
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
    if (!selected || !mergeTargetId) return;
    try {
      const merged = await ActorService.Merge(selected.actor.id, mergeTargetId);
      if (merged) {
        toast.success(`已合并至 ${merged.actor.name}`);
        setSelected(merged);
        setEditName(merged.actor.name);
        setEditAliases(merged.actor.aliases ?? []);
        setMergeTargetId(0);
        await loadActors(keyword);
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
      if (selected?.actor.id === deleteTarget.id) setSelected(null);
      setDeleteTarget(null);
      await loadActors(keyword);
    } catch (err) {
      toast.error(`删除失败: ${String(err)}`);
    }
  };

  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-6 border-b border-border pb-6">
        <div className="flex items-baseline gap-5">
          <h1 className="font-serif text-4xl font-normal tracking-tight text-foreground">演员</h1>
          <span className="font-mono text-xs text-muted-foreground tabular-nums">
            {actors.length} 位
          </span>
        </div>

        <div className="relative w-56 sm:w-64">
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

      <div className="mt-6">
        {loading && actors.length === 0 ? (
          <TableSkeleton rows={6} columns={5} label="加载演员档案..." />
        ) : actors.length === 0 ? (
          <div className="py-28 text-center font-serif text-xl text-muted-foreground">
            尚无演员档案
          </div>
        ) : (
          <div className={loading ? "opacity-60 transition-opacity" : ""}>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>姓名</TableHead>
                  <TableHead>别名</TableHead>
                  <TableHead className="w-24">性别</TableHead>
                  <TableHead className="w-24">作品数</TableHead>
                  <TableHead className="text-right">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {actors.map((a) => (
                  <TableRow key={a.id}>
                    <TableCell>
                      <button
                        type="button"
                        onClick={() => void openActor(a.id)}
                        className="font-medium text-foreground hover:text-accent cursor-pointer"
                      >
                        {a.name}
                      </button>
                    </TableCell>
                    <TableCell className="text-xs text-muted-foreground">
                      {(a.aliases ?? []).length > 0 ? (a.aliases ?? []).join(" / ") : "—"}
                    </TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">
                      {a.gender || "unknown"}
                    </TableCell>
                    <TableCell className="font-mono text-xs">{a.filmCount}</TableCell>
                    <TableCell className="text-right">
                      <div className="inline-flex items-center gap-3 text-xs">
                        <button
                          type="button"
                          onClick={() => void openActor(a.id)}
                          className="text-foreground hover:text-accent cursor-pointer"
                        >
                          档案
                        </button>
                        <button
                          type="button"
                          onClick={() => setDeleteTarget(a)}
                          className="text-muted-foreground hover:text-destructive cursor-pointer"
                        >
                          删除
                        </button>
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </div>

      {/* Actor Dossier Dialog */}
      <Dialog open={selected !== null} onOpenChange={(o) => !o && setSelected(null)}>
        <DialogContent className="max-w-2xl">
          <DialogHeader>
            <DialogTitle>{selected?.actor.name}</DialogTitle>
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
                    <SelectItem value="unknown">unknown</SelectItem>
                    <SelectItem value="female">female</SelectItem>
                    <SelectItem value="male">male</SelectItem>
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

            {/* Merge into another actor */}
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
                      .filter((a) => a.id !== selected?.actor.id)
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

            {/* Linked films */}
            {(selected?.films ?? []).length > 0 && (
              <div className="border-t border-border pt-4">
                <div className="mb-2.5 text-xs text-muted-foreground">
                  参演作品 ({selected?.films?.length})
                </div>
                <div className="flex flex-wrap gap-2">
                  {(selected?.films ?? []).map((f) => (
                    <button
                      key={f.id}
                      type="button"
                      onClick={() => {
                        setSelected(null);
                        navigate(`/metadata/${f.id}`);
                      }}
                      className="rounded-full border border-border px-3 py-1 font-mono text-xs text-foreground transition-colors hover:border-accent hover:text-accent cursor-pointer"
                    >
                      {f.number}
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>

          <DialogFooter>
            <Button variant="outline" onClick={() => setSelected(null)}>
              关闭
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
