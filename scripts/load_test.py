#!/usr/bin/env python3
"""Teste de carga reproduzível e escalabilidade horizontal (OSK-47 / E5-T08)."""

from __future__ import annotations

import concurrent.futures
import json
import os
import subprocess
import time
import urllib.error
import urllib.request
import uuid
from typing import Any

BASE_URL = os.environ.get("OSKNOW_GATEWAY_URL", "http://127.0.0.1:8080")
OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def http_json(
    method: str,
    path: str,
    body: dict[str, Any] | None = None,
    cookie: str | None = None,
) -> tuple[int, dict[str, Any], Any]:
    headers: dict[str, str] = {}
    data: bytes | None = None
    if body is not None:
        data = json.dumps(body).encode("utf-8")
        headers["Content-Type"] = "application/json"
    if cookie:
        headers["Cookie"] = f"osknow_session={cookie}"
    req = urllib.request.Request(BASE_URL + path, data=data, headers=headers, method=method)
    try:
        with OPENER.open(req, timeout=15) as resp:
            raw = resp.read().decode("utf-8")
            return resp.status, (json.loads(raw) if raw else {}), resp.headers
    except urllib.error.HTTPError as err:
        raw = err.read().decode("utf-8")
        return err.code, (json.loads(raw) if raw else {}), err.headers


def http_multipart(
    path: str,
    files: list[tuple[str, bytes, str]],
    cookie: str,
) -> tuple[int, dict[str, Any]]:
    boundary = "----OSKnowLoadTest" + uuid.uuid4().hex[:8]
    chunks: list[bytes] = []
    for filename, content_bytes, ct in files:
        chunks.append(
            (
                f"--{boundary}\r\n"
                f'Content-Disposition: form-data; name="files"; filename="{filename}"\r\n'
                f"Content-Type: {ct}\r\n\r\n"
            ).encode("utf-8")
            + content_bytes
            + b"\r\n"
        )
    chunks.append(f"--{boundary}--\r\n".encode("utf-8"))
    payload = b"".join(chunks)

    req = urllib.request.Request(
        BASE_URL + path,
        data=payload,
        headers={
            "Content-Type": f"multipart/form-data; boundary={boundary}",
            "Cookie": f"osknow_session={cookie}",
        },
        method="POST",
    )
    try:
        with OPENER.open(req, timeout=30) as resp:
            return resp.status, json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as err:
        return err.code, json.loads(err.read().decode("utf-8"))


def percentile(values: list[float], pct: float) -> float:
    ordered = sorted(values)
    idx = min(len(ordered) - 1, max(0, int(pct * (len(ordered) - 1))))
    return ordered[idx]


def main() -> None:
    email = f"loadtest-{uuid.uuid4().hex[:8]}@osknow.dev"
    worker2_name = "osknow-ingestion-worker-2"
    ws_id = ""
    uid = ""

    try:
        # 1. Setup usuário, workspace, coleção e caderno
        st, reg, hdrs = http_json(
            "POST",
            "/auth/register",
            {"email": email, "name": "Load Tester", "password": "StrongPass123!"},
        )
        assert st == 201, f"Falha no register: {st} {reg}"
        cookie = [
            sc.split("osknow_session=", 1)[1].split(";", 1)[0]
            for sc in hdrs.get_all("Set-Cookie") or []
            if "osknow_session=" in sc
        ][0]
        uid = reg["user"]["id"]
        ws_id = reg["workspace"]["id"]

        _, col, _ = http_json(
            "POST",
            f"/api/v1/workspaces/{ws_id}/collections",
            {"name": "Load Collection", "description": "Load test"},
            cookie=cookie,
        )
        col_id = col["collection"]["id"]
        _, nb, _ = http_json(
            "POST",
            f"/api/v1/workspaces/{ws_id}/notebooks",
            {"collection_id": col_id, "name": "Load Notebook", "description": "Load test"},
            cookie=cookie,
        )
        nb_id = nb["notebook"]["id"]
        print(f"Setup OK: ws={ws_id} nb={nb_id}")

        # 2. Escalar ingestion-workers para 2 réplicas em paralelo (sem conflito de porta 8084)
        subprocess.run(["docker", "rm", "-f", worker2_name], capture_output=True)
        subprocess.run(
            [
                "docker",
                "compose",
                "run",
                "-d",
                "--no-deps",
                "--rm",
                "--name",
                worker2_name,
                "ingestion-workers",
            ],
            check=True,
            capture_output=True,
        )
        time.sleep(3)
        ps_out = subprocess.run(
            ["docker", "ps", "--filter", "name=osknow-ingestion-worker", "--format", "{{.Names}}: {{.Status}}"],
            capture_output=True,
            text=True,
            check=True,
        )
        print("Workers ativos:\n" + ps_out.stdout.strip())

        # 3. Carga concorrente de ingestão: 2 lotes simultâneos x 10 arquivos (.md/.txt) = 20 jobs
        batches_files: list[list[tuple[str, bytes, str]]] = []
        for b in range(2):
            items = []
            for i in range(10):
                ext = "md" if i % 2 == 0 else "txt"
                ct = "text/markdown" if ext == "md" else "text/plain"
                body = (
                    f"# Documento Carga Lote {b} Item {i}\n\n"
                    f"Conteudo indexavel sobre escalabilidade horizontal OSKnow lote {b} item {i}.\n"
                ).encode("utf-8")
                items.append((f"load_b{b}_i{i}.{ext}", body, ct))
            batches_files.append(items)

        t_ingest_start = time.perf_counter()
        with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
            futs = [
                pool.submit(
                    http_multipart,
                    f"/api/v1/workspaces/{ws_id}/notebooks/{nb_id}/imports",
                    files,
                    cookie,
                )
                for files in batches_files
            ]
            upload_results = [f.result() for f in futs]

        batch_ids = []
        for code, res in upload_results:
            assert code == 202, f"Upload falhou: {code} {res}"
            batch_ids.append(res["batch"]["id"])

        # Aguardar conclusão de todos os 20 jobs
        completed_jobs = 0
        sample_job_id = ""
        sample_batch_id = batch_ids[0]
        for poll_idx in range(45):
            total_done = 0
            for bid in batch_ids:
                st_det, b_det, _ = http_json("GET", f"/api/v1/workspaces/{ws_id}/imports/{bid}", cookie=cookie)
                if st_det != 200:
                    if poll_idx == 0:
                        print(f"Poll warning: HTTP={st_det} {b_det}")
                    continue
                jobs = b_det.get("jobs", [])
                if not sample_job_id and jobs:
                    sample_job_id = jobs[0]["id"]
                total_done += sum(1 for j in jobs if j["status"] == "concluído")
                failed = [j for j in jobs if j["status"] == "erro"]
                assert not failed, f"Job falhou: {failed}"
            completed_jobs = total_done
            if completed_jobs == 20:
                break
            time.sleep(1.0)

        ingest_elapsed = time.perf_counter() - t_ingest_start
        assert completed_jobs == 20, f"Jobs concluídos={completed_jobs}/20"

        # Verificar idempotência (retry em job já concluído deve retornar requeued: false)
        st_ret, res_ret, _ = http_json(
            "POST",
            f"/api/v1/workspaces/{ws_id}/imports/{sample_batch_id}/jobs/{sample_job_id}/retry",
            cookie=cookie,
        )
        assert st_ret == 200 and res_ret.get("requeued") is False, f"Retry não idempotente: {st_ret} {res_ret}"

        # Confirmar contagem exata sem duplicidade no banco/API
        _, docs_res, _ = http_json("GET", f"/api/v1/workspaces/{ws_id}/notebooks/{nb_id}/documents", cookie=cookie)
        docs = docs_res.get("documents", [])
        assert len(docs) == 20, f"Esperado 20 documentos, obtido {len(docs)}"
        print(
            f"Ingestão OK: 20/20 jobs concluídos em {ingest_elapsed:.2f}s "
            f"({20.0 / ingest_elapsed:.2f} jobs/s), 0 duplicados, retry idempotente=OK"
        )

        # Aguardar indexação assíncrona dos 20 documentos em document_chunks
        for _ in range(60):
            chk = subprocess.run(
                [
                    "docker",
                    "exec",
                    "osknow-postgres",
                    "psql",
                    "-U",
                    "osknow",
                    "-d",
                    "osknow",
                    "-tAc",
                    f"SELECT COUNT(DISTINCT document_id) FROM document_chunks WHERE workspace_id = '{ws_id}';",
                ],
                capture_output=True,
                text=True,
                check=True,
            )
            if int(chk.stdout.strip() or "0") >= 20:
                break
            time.sleep(0.25)

        # 4. Carga concorrente de Busca Híbrida: 30 requisições em 5 threads (5 workspaces para evitar 429 do rate-limit por tenant)
        search_targets: list[tuple[str, str]] = [(ws_id, cookie)]
        extra_cleanup: list[tuple[str, str]] = []
        for t_idx in range(1, 5):
            e_t = f"loadtest-s{t_idx}-{uuid.uuid4().hex[:6]}@osknow.dev"
            st_t, reg_t, hdr_t = http_json(
                "POST",
                "/auth/register",
                {"email": e_t, "name": f"Load Search {t_idx}", "password": "StrongPass123!"},
            )
            assert st_t == 201
            c_t = [
                sc.split("osknow_session=", 1)[1].split(";", 1)[0]
                for sc in hdr_t.get_all("Set-Cookie") or []
                if "osknow_session=" in sc
            ][0]
            u_t = reg_t["user"]["id"]
            w_t = reg_t["workspace"]["id"]
            _, col_t, _ = http_json("POST", f"/api/v1/workspaces/{w_t}/collections", {"name": "C", "description": "D"}, cookie=c_t)
            _, nb_t, _ = http_json("POST", f"/api/v1/workspaces/{w_t}/notebooks", {"collection_id": col_t["collection"]["id"], "name": "N", "description": "D"}, cookie=c_t)
            http_json(
                "POST",
                f"/api/v1/workspaces/{w_t}/notebooks/{nb_t['notebook']['id']}/documents",
                {"title": "Doc Carga", "content": "Conteudo sobre escalabilidade horizontal OSKnow.", "content_format": "markdown", "origin": "human"},
                cookie=c_t,
            )
            search_targets.append((w_t, c_t))
            extra_cleanup.append((w_t, u_t))

        def run_search(idx: int) -> tuple[int, float, int]:
            w_target, c_target = search_targets[idx % len(search_targets)]
            t0 = time.perf_counter()
            code, payload, _ = http_json(
                "POST",
                f"/api/v1/workspaces/{w_target}/search",
                {"query": "escalabilidade horizontal OSKnow", "mode": "hybrid"},
                cookie=c_target,
            )
            dt_ms = (time.perf_counter() - t0) * 1000.0
            return code, dt_ms, int(payload.get("total", 0))

        t_search_start = time.perf_counter()
        with concurrent.futures.ThreadPoolExecutor(max_workers=5) as pool:
            search_results = list(pool.map(run_search, range(30)))
        search_elapsed = time.perf_counter() - t_search_start

        for w_t, u_t in extra_cleanup:
            subprocess.run(
                ["docker", "exec", "-i", "osknow-postgres", "psql", "-U", "osknow", "-d", "osknow"],
                input=(
                    f"DELETE FROM document_chunks WHERE workspace_id = '{w_t}';"
                    f"DELETE FROM sessions WHERE user_id = '{u_t}';"
                    f"DELETE FROM workspace_members WHERE user_id = '{u_t}' OR workspace_id = '{w_t}';"
                ).encode("utf-8"),
                capture_output=True,
            )

        latencies = [r[1] for r in search_results]
        errors_5xx = [r for r in search_results if r[0] >= 500]
        non_200 = [r for r in search_results if r[0] != 200]
        p50 = percentile(latencies, 0.50)
        p95 = percentile(latencies, 0.95)
        throughput = 30.0 / search_elapsed

        assert not errors_5xx and not non_200, f"Erros na busca: {non_200}"
        assert p95 <= 1500.0, f"p95 excedeu 1500ms: {p95:.2f}ms"
        print(
            f"Busca Híbrida OK: 30/30 (0 erros 5xx), p50={p50:.2f}ms, p95={p95:.2f}ms, "
            f"throughput={throughput:.2f} req/s"
        )

    finally:
        subprocess.run(["docker", "rm", "-f", worker2_name], capture_output=True)
        if ws_id:
            subprocess.run(
                ["docker", "exec", "osknow-core", "rm", "-rf", f"/var/lib/osknow/library/{ws_id}"],
                capture_output=True,
            )
            sql = f"""
            DELETE FROM document_chunks WHERE workspace_id = '{ws_id}';
            DELETE FROM import_jobs WHERE workspace_id = '{ws_id}';
            DELETE FROM import_batches WHERE workspace_id = '{ws_id}';
            DELETE FROM permissions WHERE workspace_id = '{ws_id}';
            DELETE FROM invitations WHERE workspace_id = '{ws_id}';
            DELETE FROM sessions WHERE user_id = '{uid}';
            DELETE FROM workspace_members WHERE user_id = '{uid}' OR workspace_id = '{ws_id}';
            """
            subprocess.run(
                ["docker", "exec", "-i", "osknow-postgres", "psql", "-U", "osknow", "-d", "osknow"],
                input=sql.encode("utf-8"),
                capture_output=True,
            )
        print("Cleanup concluído.")


if __name__ == "__main__":
    main()
