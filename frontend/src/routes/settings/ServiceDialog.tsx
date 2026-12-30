import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { TriangleAlert } from 'lucide-react';
import { Alert, AlertDescription } from '@nasnet-community/ui';
import { Button, Dialog, FormError, Input, Label, Stack } from '@nasnet/ui';
import type { UpdateIPServiceRequest } from '../../api';
import { isPort } from '../../utils/validators';
import {
  PANEL_SSH_PORT,
  PANEL_SSH_SERVICE,
  isAddressOrPrefix,
  splitAddresses,
  type ServiceRow,
} from './services';

interface Props {
  service: ServiceRow;
  services: ServiceRow[];
  onCancel: () => void;
  onSubmit: (request: UpdateIPServiceRequest) => Promise<void>;
}

export function ServiceDialog({ service, services, onCancel, onSubmit }: Props) {
  const { t } = useTranslation('tools');
  const savedAddresses = splitAddresses(service.address ?? '');
  const [port, setPort] = useState(String(service.port));
  const [address, setAddress] = useState(savedAddresses.join(', '));
  const [touched, setTouched] = useState({ port: false, address: false });
  const [busy, setBusy] = useState(false);

  const trimmedPort = port.trim();
  const portValid = /^\d+$/.test(trimmedPort) && isPort(trimmedPort);
  const portNumber = Number(trimmedPort);
  const portOwner =
    portValid && portNumber !== service.port
      ? services.find((other) => other.id !== service.id && other.port === portNumber)
      : undefined;
  const addresses = splitAddresses(address);

  const errors = {
    port: !portValid
      ? t('settings.services.form.portInvalid')
      : portOwner
        ? t('settings.services.form.portInUse', { port: portNumber, name: portOwner.name })
        : null,
    address: addresses.every(isAddressOrPrefix) ? null : t('settings.services.form.addressInvalid'),
  };

  const submit = async () => {
    setTouched({ port: true, address: true });
    if (errors.port || errors.address) return;
    const request: UpdateIPServiceRequest = {};
    if (portNumber !== service.port) request.port = portNumber;
    if (addresses.join(',') !== savedAddresses.join(',')) request.address = addresses.join(',');
    setBusy(true);
    await onSubmit(request).catch(() => undefined);
    setBusy(false);
  };

  return (
    <Dialog
      open
      onClose={() => (busy ? undefined : onCancel())}
      title={t('settings.services.form.title', { name: service.name })}
      size="sm"
      footer={
        <>
          <Button variant="ghost" onClick={onCancel} disabled={busy}>
            {t('common.cancel')}
          </Button>
          <Button variant="primary" onClick={submit} disabled={busy}>
            {busy ? t('settings.services.form.saving') : t('settings.services.form.save')}
          </Button>
        </>
      }
    >
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <Stack $gap="var(--space-md)">
          {service.name === PANEL_SSH_SERVICE ? (
            <Alert variant="warning" data-testid="ssh-service-warning">
              <TriangleAlert aria-hidden />
              <AlertDescription>
                {t('settings.services.form.sshWarning', { port: PANEL_SSH_PORT })}
              </AlertDescription>
            </Alert>
          ) : null}
          <Label>
            <span>{t('settings.services.form.port')}</span>
            <Input
              value={port}
              onChange={(e) => setPort(e.target.value)}
              onBlur={() => setTouched((v) => ({ ...v, port: true }))}
              inputMode="numeric"
              autoComplete="off"
              dir="ltr"
              disabled={busy}
              aria-label={t('settings.services.form.port')}
              aria-invalid={touched.port && !!errors.port}
            />
            {touched.port && errors.port ? <FormError>{errors.port}</FormError> : null}
          </Label>
          <Label>
            <span>{t('settings.services.form.address')}</span>
            <Input
              value={address}
              onChange={(e) => setAddress(e.target.value)}
              onBlur={() => setTouched((v) => ({ ...v, address: true }))}
              placeholder="192.168.88.0/24, 10.0.0.0/8"
              autoComplete="off"
              dir="ltr"
              disabled={busy}
              aria-label={t('settings.services.form.address')}
              aria-invalid={touched.address && !!errors.address}
            />
            {touched.address && errors.address ? (
              <FormError>{errors.address}</FormError>
            ) : (
              <span className="text-xs text-muted-foreground">
                {t('settings.services.form.addressHint')}
              </span>
            )}
          </Label>
          <button type="submit" hidden aria-hidden tabIndex={-1} />
        </Stack>
      </form>
    </Dialog>
  );
}
