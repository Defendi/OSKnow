import { ApiClient, ApiError } from '@/infrastructure/api-client';
import { describe, expect, it, vi } from 'vitest';

describe('ApiClient', () => {
  it('envia credentials: include e valida sessão sem usar localStorage para tokens', async () => {
    const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(
      new Response(
        JSON.stringify({
          user: { id: 'u-1', email: 'ana@osknow.dev', name: 'Ana' },
          workspace: {
            id: 'ws-1',
            name: 'Pessoal',
            slug: 'pessoal',
            owner_user_id: 'u-1',
          },
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    );

    const setItemSpy = vi.spyOn(Storage.prototype, 'setItem');
    const client = new ApiClient(fetchMock);
    const session = await client.getSession();

    expect(session.user.email).toBe('ana@osknow.dev');
    expect(fetchMock).toHaveBeenCalledWith(
      '/auth/me',
      expect.objectContaining({ credentials: 'include' }),
    );
    expect(setItemSpy).not.toHaveBeenCalled();
    setItemSpy.mockRestore();
  });

  it('mapeia 403 Forbidden para ApiError com isForbidden = true', async () => {
    const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(
      new Response(JSON.stringify({ error: 'acesso negado ao caderno' }), {
        status: 403,
        headers: { 'Content-Type': 'application/json' },
      }),
    );

    const client = new ApiClient(fetchMock);
    await expect(client.getDocument('ws-1', 'doc-secret')).rejects.toMatchObject({
      name: 'ApiError',
      status: 403,
      isForbidden: true,
      message: 'acesso negado ao caderno',
    });
  });

  it('mapeia 404 Not Found para ApiError com isNotFound = true', async () => {
    const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(
      new Response(JSON.stringify({ error: 'documento não encontrado' }), {
        status: 404,
        headers: { 'Content-Type': 'application/json' },
      }),
    );

    const client = new ApiClient(fetchMock);
    await expect(client.getDocument('ws-1', 'doc-inexistente')).rejects.toMatchObject({
      name: 'ApiError',
      status: 404,
      isNotFound: true,
    });
  });

  it('mapeia 409 Conflict ao atualizar documento com base_version desatualizada', async () => {
    const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(
      new Response(JSON.stringify({ error: 'conflito de versão: base_version desatualizada' }), {
        status: 409,
        headers: { 'Content-Type': 'application/json' },
      }),
    );

    const client = new ApiClient(fetchMock);
    let captured: unknown;
    try {
      await client.updateDocument('ws-1', 'doc-1', {
        base_version: 1,
        title: 'Nota',
        content: 'Texto atualizado',
      });
    } catch (err) {
      captured = err;
    }

    expect(captured).toBeInstanceOf(ApiError);
    const apiErr = captured as ApiError;
    expect(apiErr.status).toBe(409);
    expect(apiErr.isConflict).toBe(true);
    expect(apiErr.message).toContain('base_version');
  });
});
