#!/usr/bin/env python3
"""Registra fonte de presenca sem rotacionar credenciais existentes. Uso autorizado por ambiente."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
from urllib.parse import urlsplit


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--postgres-container', required=True)
    parser.add_argument('--source', default='crow')
    parser.add_argument('--label', default='Crow')
    parser.add_argument('--domain', required=True)
    parser.add_argument('--api-url', required=True)
    parser.add_argument('--config-file', type=Path, required=True)
    args = parser.parse_args()
    if not re.fullmatch(r'[a-z0-9_-]{1,40}', args.source):
        raise ValueError('fonte invalida')
    url = urlsplit(args.api_url)
    if url.scheme not in ('https', 'http') or not url.hostname or url.username or url.password:
        raise ValueError('URL invalida')
    os.umask(0o077)
    def query(sql, **params):
        command = ['docker', 'exec', '-i', args.postgres_container, 'sh', '-c',
                   'exec psql -X -q -A -t -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" "$@" -f -', 'presence']
        command += [item for key, value in params.items() for item in ('--set', f'{key}={value}')]
        result = subprocess.run(command, input=sql, text=True, capture_output=True, check=False, timeout=10)
        if result.returncode:
            raise RuntimeError('registro da fonte falhou; verificar schema/conexao sem expor credenciais')
        return result.stdout.strip()
    saved = query("select token_hash from obs.public_sources where id=:'source';", source=args.source)
    if args.config_file.exists():
        config = json.loads(args.config_file.read_text())
        token = config['token']
        if config['apiUrl'] != args.api_url:
            raise RuntimeError('URL existente diverge; revisar configuracao, nao substituir automaticamente')
    elif saved:
        raise RuntimeError('fonte ja existe, mas credencial local esta ausente; recuperar, nao rotacionar')
    else:
        token = secrets.token_urlsafe(32)
        config = {'apiUrl': args.api_url, 'token': token}
        args.config_file.parent.mkdir(parents=True, exist_ok=True)
        with args.config_file.open('x') as output:
            json.dump(config, output)
    digest = hashlib.sha256(token.encode()).hexdigest()
    if saved and saved != digest:
        raise RuntimeError('credencial existente diverge; nenhuma alteracao realizada')
    query("""insert into obs.public_sources(id,label,domain,token_hash)
values (:'source',:'label',:'domain',:'digest') on conflict(id) do nothing;""",
          source=args.source, label=args.label, domain=args.domain, digest=digest)
    if query("select token_hash from obs.public_sources where id=:'source';", source=args.source) != digest:
        raise RuntimeError('fonte usa outra credencial; recuperar sem rotacionar')
    print('Fonte registrada; credencial preservada em arquivo local protegido, sem exibir valores.')


if __name__ == '__main__':
    main()
