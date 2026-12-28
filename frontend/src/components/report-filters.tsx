import { t } from "../i18n";
import { Bot, FolderKanban, Users } from "lucide-react";
import type { FilterOptions } from "../lib/types";
import { SearchSelect, type SearchSelectOption } from "./search-select";

// 统计页顶部的项目与归属筛选，文案与 Multica 统计页一致；
// 数据量大时项目 / 小队可能跨多个工作区，下拉支持搜索、键盘选择与一键清除。
export function ReportFilterControls({
  options,
  projectId,
  squadId,
  onProjectChange,
  onSquadChange,
}: {
  options: FilterOptions | null;
  projectId: string;
  squadId: string;
  onProjectChange: (value: string) => void;
  onSquadChange: (value: string) => void;
}) {
  const projects = options?.projects || [];
  const squads = options?.squads || [];
  const selectedProject = projects.find((p) => p.id === projectId);
  const selectedSquad = squadId && squadId !== "__standalone__" ? squads.find((s) => s.id === squadId) : undefined;
  const projectWorkspace = selectedProject?.workspace_id || "";
  const squadWorkspace = selectedSquad?.workspace_id || "";
  // 项目与 Squad 都归属工作区：选了 Squad 只列同工作区项目，选了项目只列同工作区 Squad。
  // 仅独立智能体不属于具体工作区，不限制项目列表。
  const visibleProjects = squadWorkspace
    ? projects.filter((p) => !p.workspace_id || p.workspace_id === squadWorkspace)
    : projects;
  const visibleSquads = projectWorkspace
    ? squads.filter((s) => !s.workspace_id || s.workspace_id === projectWorkspace)
    : squads;
  const projectOptions: SearchSelectOption[] = visibleProjects.map((p) => ({
    value: p.id,
    label: p.name,
    hint: p.workspace || undefined,
    icon: <FolderKanban className="size-3.5" />,
  }));
  const squadOptions: SearchSelectOption[] = visibleSquads.map((s) => ({
    value: s.id,
    label: s.name,
    hint: [s.workspace, s.archived ? t("已归档") : ""].filter(Boolean).join(" · ") || undefined,
    icon: <Users className="size-3.5" />,
    group: t("小队"),
  }));
  const projectLabel = selectedProject?.name || (projectId ? t("筛选项目") : t("全部项目"));
  const squadLabel =
    squadId === "__standalone__" ? t("仅独立智能体") : selectedSquad?.name || (squadId ? t("筛选归属") : t("全部归属"));
  return (
    <>
      <SearchSelect
        ariaLabel={t("按项目筛选")}
        value={projectId}
        valueLabel={projectLabel}
        valueIcon={<FolderKanban className="size-3.5 text-muted-foreground" />}
        searchPlaceholder={t("搜索项目或工作区")}
        emptyText={t("没有匹配的项目")}
        // 项目可能跨多个工作区、数量多：即使当前列表短也保留搜索，不随数据量改变交互。
        searchable
        pinnedOptions={[{ value: "", label: t("全部项目"), icon: <FolderKanban className="size-3.5" /> }]}
        options={projectOptions}
        onChange={onProjectChange}
      />
      <SearchSelect
        ariaLabel={t("按归属筛选")}
        value={squadId}
        valueLabel={squadLabel}
        valueIcon={
          squadId === "__standalone__" ? (
            <Bot className="size-3.5 text-muted-foreground" />
          ) : (
            <Users className="size-3.5 text-muted-foreground" />
          )
        }
        searchPlaceholder={t("搜索小队或工作区")}
        emptyText={t("没有匹配的小队")}
        searchable
        pinnedOptions={[
          { value: "", label: t("全部归属"), icon: <Users className="size-3.5" /> },
          { value: "__standalone__", label: t("仅独立智能体"), hint: t("没有归属小队的运行"), icon: <Bot className="size-3.5" /> },
        ]}
        options={squadOptions}
        onChange={onSquadChange}
      />
    </>
  );
}
