import React, { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ArrowDown, ArrowUp, ArrowUpDown } from 'lucide-react';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  cn,
} from '@nasnet-community/ui';
import { sortRows, type SortDirection, type SortState, type SortValue } from './sortRows';

export type { SortDirection, SortState, SortValue } from './sortRows';

export interface DataTableColumn<T> {
  key: string;
  header: string;
  render: (row: T) => React.ReactNode;
  width?: string;
  /**
   * Value the column sorts by. Defaults to the row property named by `key`.
   * Numbers sort by value, text alphabetically, and empty values go last.
   */
  sortValue?: (row: T) => SortValue;
  /** Set to false for columns that hold buttons or toggles. Defaults to true. */
  sortable?: boolean;
}

export interface DataTableProps<T> {
  columns: DataTableColumn<T>[];
  rows: T[];
  rowKey: (row: T) => string;
  onRowClick?: (row: T) => void;
  emptyMessage?: string;
  emptyIcon?: React.ReactNode;
  caption?: string;
  selectedId?: string | null;
}

const ARIA_SORT: Record<SortDirection, 'ascending' | 'descending'> = {
  asc: 'ascending',
  desc: 'descending',
};

function columnValue<T>(column: DataTableColumn<T>, row: T): SortValue {
  if (column.sortValue) return column.sortValue(row);
  const raw = (row as Record<string, unknown>)[column.key];
  return typeof raw === 'string' || typeof raw === 'number' || typeof raw === 'boolean'
    ? raw
    : raw === null || raw === undefined
      ? null
      : String(raw);
}

const isSortable = <T,>(column: DataTableColumn<T>) =>
  column.sortable !== false && column.header !== '';

export function DataTable<T>({
  columns,
  rows,
  rowKey,
  onRowClick,
  emptyMessage,
  emptyIcon,
  caption,
  selectedId,
}: DataTableProps<T>): React.ReactElement {
  const { t } = useTranslation('ui');
  const [sort, setSort] = useState<SortState | null>(null);

  const sortColumn = sort ? columns.find((c) => c.key === sort.key) : undefined;
  const sortedRows = useMemo(() => {
    if (!sort || !sortColumn || !isSortable(sortColumn)) return rows;
    return sortRows(rows, (row) => columnValue(sortColumn, row), sort.direction);
  }, [rows, sort, sortColumn]);

  const toggleSort = (key: string) =>
    setSort((prev) =>
      prev && prev.key === key
        ? { key, direction: prev.direction === 'asc' ? 'desc' : 'asc' }
        : { key, direction: 'asc' },
    );

  if (rows.length === 0) {
    return (
      <div className="overflow-auto rounded-md border border-border">
        {caption ? (
          <div className="p-6 text-center text-sm text-muted-foreground">{caption}</div>
        ) : null}
        <div className="p-6 text-center text-sm text-muted-foreground">
          {emptyIcon ? (
            <div className="mb-2 flex justify-center text-muted-foreground">{emptyIcon}</div>
          ) : null}
          <div>{emptyMessage ?? t('dataTable.empty')}</div>
        </div>
      </div>
    );
  }
  return (
    <Table>
      {caption ? <caption className="caption-top p-2">{caption}</caption> : null}
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          {columns.map((c) => {
            const sortable = isSortable(c);
            const active = sortable && sort?.key === c.key ? sort.direction : null;
            return (
              <TableHead
                key={c.key}
                className={cn(sortable && 'p-0')}
                style={c.width ? { width: c.width } : undefined}
                scope="col"
                aria-sort={sortable ? (active ? ARIA_SORT[active] : 'none') : undefined}
              >
                {sortable ? (
                  <button
                    type="button"
                    className={cn(
                      'group inline-flex h-10 w-full cursor-pointer items-center gap-1 px-3.5 text-start uppercase outline-none hover:text-foreground focus-visible:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset',
                      !!active && 'text-foreground',
                    )}
                    onClick={() => toggleSort(c.key)}
                    title={t('dataTable.sortBy', { column: c.header })}
                  >
                    <span>{c.header}</span>
                    <span
                      className={cn(
                        'inline-flex shrink-0 opacity-0 transition-opacity group-hover:opacity-60 group-focus-visible:opacity-60',
                        !!active && 'opacity-100 group-hover:opacity-100',
                      )}
                      aria-hidden
                    >
                      {active === 'asc' ? (
                        <ArrowUp size={12} strokeWidth={2.25} />
                      ) : active === 'desc' ? (
                        <ArrowDown size={12} strokeWidth={2.25} />
                      ) : (
                        <ArrowUpDown size={12} strokeWidth={2} />
                      )}
                    </span>
                  </button>
                ) : (
                  c.header
                )}
              </TableHead>
            );
          })}
        </TableRow>
      </TableHeader>
      <TableBody>
        {sortedRows.map((row) => {
          const key = rowKey(row);
          const selected = selectedId === key;
          return (
            <TableRow
              key={key}
              data-state={selected ? 'selected' : undefined}
              className={cn(onRowClick ? 'cursor-pointer' : 'hover:bg-transparent')}
              onClick={onRowClick ? () => onRowClick(row) : undefined}
            >
              {columns.map((c) => (
                <TableCell key={c.key} className="text-foreground">
                  {c.render(row)}
                </TableCell>
              ))}
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}
