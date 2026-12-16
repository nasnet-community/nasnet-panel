import { useCallback, useEffect, useRef, useState, type ChangeEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import {
  ArchiveRestore,
  DatabaseBackup,
  Download,
  Plus,
  SearchX,
  Trash2,
  TriangleAlert,
  Upload,
} from 'lucide-react';
import {
  Button,
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  DataTable,
  Inline,
  Label,
  PasswordInput,
  Skeleton,
  Stack,
  Tooltip,
  useToast,
  type DataTableColumn,
} from '@nasnet/ui';
import { useFormat } from '../utils/useFormat';
import {
  ApiError,
  createBackup,
  deleteBackup,
  downloadBackup,
  fetchBackups,
  isAbortError,
  MAX_UPLOADED_BACKUP_BYTES,
  restoreBackup,
  restoreBackupFromFile,
  type BackupFileResponse,
  type SystemCredentials,
} from '../api';

interface Props {
  creds: SystemCredentials | null;
}

type PendingRestore = { kind: 'stored'; backup: BackupFileResponse } | { kind: 'file'; file: File };

// Wraps a file name in a first-strong isolate so it keeps its order inside Persian text.
const isolate = (text: string) => `\u2068${text}\u2069`;

function saveBlob(filename: string, blob: Blob) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  URL.revokeObjectURL(url);
}

export function BackupsCard({ creds }: Props) {
  const { t } = useTranslation('tools');
  const toast = useToast();
  const navigate = useNavigate();
  const format = useFormat();
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [backups, setBackups] = useState<BackupFileResponse[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [downloading, setDownloading] = useState<string | null>(null);
  const [pendingRestore, setPendingRestore] = useState<PendingRestore | null>(null);
  const [backupPassword, setBackupPassword] = useState('');
  const [pendingDelete, setPendingDelete] = useState<BackupFileResponse | null>(null);
  const [restoring, setRestoring] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const reload = useCallback(
    async (signal?: AbortSignal) => {
      if (!creds) {
        setLoading(false);
        setError(t('common.missingCredentials'));
        return;
      }
      setError(null);
      try {
        setBackups(await fetchBackups(creds, signal));
      } catch (err) {
        if (isAbortError(err)) return;
        setError(err instanceof Error ? err.message : t('backups.loadFailed'));
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [creds, t],
  );

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    void reload(controller.signal);
    return () => controller.abort();
  }, [reload]);

  const notifyError = (title: string, err: unknown) => {
    toast.notify({
      title,
      description: err instanceof Error ? err.message : undefined,
      tone: 'danger',
    });
  };

  const create = async () => {
    if (!creds) return;
    setCreating(true);
    try {
      const created = await createBackup(creds);
      toast.notify({
        title: t('backups.toasts.created', { file: isolate(created.filename) }),
        tone: 'success',
      });
      await reload();
    } catch (err) {
      notifyError(t('backups.toasts.createFailed'), err);
    } finally {
      setCreating(false);
    }
  };

  const download = async (backup: BackupFileResponse) => {
    if (!creds) return;
    setDownloading(backup.filename);
    try {
      saveBlob(backup.filename, await downloadBackup(creds, backup.filename));
    } catch (err) {
      notifyError(t('backups.toasts.downloadFailed'), err);
    } finally {
      setDownloading(null);
    }
  };

  const pickFile = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    // Clear the input so picking the same file again still fires a change event.
    event.target.value = '';
    if (!file) return;
    if (!file.name.toLowerCase().endsWith('.backup')) {
      toast.notify({
        title: t('backups.toasts.wrongFileType'),
        description: t('backups.toasts.wrongFileTypeHint'),
        tone: 'danger',
      });
      return;
    }
    if (file.size > MAX_UPLOADED_BACKUP_BYTES) {
      toast.notify({
        title: t('backups.toasts.fileTooLarge'),
        description: t('backups.toasts.fileTooLargeHint'),
        tone: 'danger',
      });
      return;
    }
    if (file.size === 0) {
      toast.notify({ title: t('backups.toasts.fileEmpty'), tone: 'danger' });
      return;
    }
    setBackupPassword('');
    setPendingRestore({ kind: 'file', file });
  };

  const restoreFileErrorDescription = (err: unknown) => {
    if (err instanceof ApiError) {
      if (err.status === 502) return t('backups.toasts.sshUnavailable');
      if (err.status === 413) return t('backups.toasts.fileTooLargeHint');
      if (err.status === 400) return t('backups.toasts.fileRejected', { reason: err.message });
    }
    return err instanceof Error ? err.message : undefined;
  };

  const confirmRestore = async () => {
    if (!creds || !pendingRestore) return;
    setRestoring(true);
    try {
      if (pendingRestore.kind === 'file') {
        await restoreBackupFromFile(creds, pendingRestore.file, backupPassword);
      } else {
        await restoreBackup(creds, pendingRestore.backup.filename);
      }
    } catch (err) {
      if (pendingRestore.kind === 'file') {
        toast.notify({
          title: t('backups.toasts.restoreFailed'),
          description: restoreFileErrorDescription(err),
          tone: 'danger',
        });
      } else {
        notifyError(t('backups.toasts.restoreFailed'), err);
      }
      setRestoring(false);
      return;
    }
    setRestoring(false);
    setPendingRestore(null);
    setBackupPassword('');
    toast.notify({ title: t('backups.toasts.restoreStarted'), tone: 'warning' });
    navigate('/');
  };

  const confirmDelete = async () => {
    if (!creds || !pendingDelete) return;
    const target = pendingDelete;
    setDeleting(true);
    try {
      await deleteBackup(creds, target.filename);
    } catch (err) {
      notifyError(t('backups.toasts.deleteFailed'), err);
      setDeleting(false);
      return;
    }
    setDeleting(false);
    setPendingDelete(null);
    toast.notify({
      title: t('backups.toasts.deleted', { file: isolate(target.filename) }),
      tone: 'info',
    });
    await reload();
  };

  const busy = creating || restoring || deleting;

  const columns: DataTableColumn<BackupFileResponse>[] = [
    {
      key: 'filename',
      header: t('backups.columns.name'),
      render: (row) => (
        <span className="break-all font-mono text-sm" dir="ltr">
          {row.filename}
        </span>
      ),
    },
    {
      key: 'date',
      header: t('backups.columns.date'),
      render: (row) => <span dir="ltr">{row.date}</span>,
    },
    {
      key: 'size',
      header: t('backups.columns.size'),
      width: '110px',
      render: (row) => <span dir="ltr">{row.size}</span>,
      sortValue: (row) => row.sizeBytes,
    },
    {
      key: 'actions',
      header: '',
      sortable: false,
      width: '170px',
      render: (row) => (
        <Inline>
          <Tooltip label={t('backups.download')}>
            <Button
              size="sm"
              variant="secondary"
              disabled={!creds || downloading === row.filename}
              loading={downloading === row.filename}
              aria-label={t('backups.downloadFor', { file: row.filename })}
              onClick={() => {
                void download(row);
              }}
            >
              {downloading === row.filename ? null : <Download size={14} aria-hidden />}
            </Button>
          </Tooltip>
          <Tooltip label={t('backups.restore')}>
            <Button
              size="sm"
              variant="secondary"
              disabled={!creds || busy}
              aria-label={t('backups.restoreFor', { file: row.filename })}
              onClick={() => setPendingRestore({ kind: 'stored', backup: row })}
            >
              <ArchiveRestore size={14} aria-hidden />
            </Button>
          </Tooltip>
          <Tooltip label={t('backups.delete')}>
            <Button
              size="sm"
              variant="danger"
              disabled={!creds || busy}
              aria-label={t('backups.deleteFor', { file: row.filename })}
              onClick={() => setPendingDelete(row)}
            >
              <Trash2 size={14} aria-hidden />
            </Button>
          </Tooltip>
        </Inline>
      ),
    },
  ];

  return (
    <Card data-testid="backups-card">
      <CardHeader className="flex-row items-start justify-between gap-3 [&>:first-child]:min-w-0">
        <div>
          <CardTitle>
            <Inline>
              <DatabaseBackup size={16} aria-hidden /> {t('backups.title')}
            </Inline>
          </CardTitle>
          <CardDescription>{t('backups.description')}</CardDescription>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <Button
            size="sm"
            variant="secondary"
            onClick={() => fileInputRef.current?.click()}
            disabled={!creds || busy}
          >
            <Upload size={14} aria-hidden /> {t('backups.restoreFromFile')}
          </Button>
          <input
            ref={fileInputRef}
            type="file"
            accept=".backup"
            hidden
            data-testid="backup-file-input"
            onChange={pickFile}
          />
          <Button
            size="sm"
            variant="success"
            onClick={() => {
              void create();
            }}
            disabled={!creds || busy}
            loading={creating}
          >
            {creating ? (
              t('backups.creating')
            ) : (
              <>
                <Plus size={14} aria-hidden /> {t('backups.create')}
              </>
            )}
          </Button>
        </div>
      </CardHeader>

      {loading && backups.length === 0 ? (
        <div className="grid grid-cols-[180px_1fr] gap-x-3 gap-y-2" data-testid="backups-skeleton">
          <Skeleton width={180} height={14} />
          <Skeleton height={36} />
          <Skeleton width={180} height={14} />
          <Skeleton height={36} />
        </div>
      ) : error ? (
        <div className="flex flex-col items-center gap-2 p-6 text-center text-muted-foreground">
          <SearchX size={28} aria-hidden className="text-muted-foreground opacity-70" />
          <p>{error}</p>
        </div>
      ) : (
        <DataTable
          columns={columns}
          rows={backups}
          rowKey={(row) => row.filename}
          emptyMessage={t('backups.empty')}
        />
      )}

      <ConfirmDialog
        open={!!pendingRestore}
        title={t('backups.confirmRestore.title')}
        description={
          pendingRestore?.kind === 'stored'
            ? t('backups.confirmRestore.description', {
                file: isolate(pendingRestore.backup.filename),
              })
            : pendingRestore?.kind === 'file'
              ? t('backups.confirmRestoreFile.description', {
                  file: isolate(pendingRestore.file.name),
                  size: isolate(format.bytes(pendingRestore.file.size)),
                })
              : undefined
        }
        confirmLabel={restoring ? t('backups.restoring') : t('backups.restore')}
        destructive
        onConfirm={confirmRestore}
        onCancel={() => (restoring ? undefined : setPendingRestore(null))}
      >
        {pendingRestore?.kind === 'file' ? (
          <Stack>
            <div className="flex items-start gap-1 rounded-sm border border-warning bg-surface-alt p-2 text-sm">
              <TriangleAlert size={16} aria-hidden className="mt-0.5 shrink-0 text-warning" />
              <p>{t('backups.confirmRestoreFile.sameRouter')}</p>
            </div>
            <Label>
              <span>{t('backups.confirmRestoreFile.password')}</span>
              <PasswordInput
                value={backupPassword}
                onChange={(e) => setBackupPassword(e.target.value)}
                autoComplete="off"
                aria-label={t('backups.confirmRestoreFile.password')}
                placeholder={t('backups.confirmRestoreFile.passwordPlaceholder')}
                disabled={restoring}
              />
            </Label>
          </Stack>
        ) : null}
      </ConfirmDialog>
      <ConfirmDialog
        open={!!pendingDelete}
        title={t('backups.confirmDelete.title')}
        description={
          pendingDelete
            ? t('backups.confirmDelete.description', { file: isolate(pendingDelete.filename) })
            : undefined
        }
        confirmLabel={deleting ? t('backups.deleting') : t('backups.delete')}
        destructive
        onConfirm={confirmDelete}
        onCancel={() => (deleting ? undefined : setPendingDelete(null))}
      />
    </Card>
  );
}
