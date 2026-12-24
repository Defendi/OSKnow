import type { DocumentBacklinksResult } from '@/domain/models';

export interface BacklinksPanelOptions {
  data: DocumentBacklinksResult | null;
  onOpenDocument: (documentId: string, notebookId: string) => void;
}

export function buildBacklinksPanel(options: BacklinksPanelOptions): HTMLElement {
  const { data, onOpenDocument } = options;
  const backlinks = data?.backlinks ?? [];

  const section = document.createElement('section');
  section.className = 'inspector-section';
  section.setAttribute('data-testid', 'inspector-backlinks-section');

  const heading = document.createElement('h3');
  heading.textContent = `Notas Relacionadas (Backlinks) (${backlinks.length})`;
  section.appendChild(heading);

  if (backlinks.length === 0) {
    const empty = document.createElement('p');
    empty.className = 'backlinks-empty';
    empty.textContent =
      'Nenhuma nota referencia este documento ainda. Use [[Título da Nota]] para criar conexões.';
    section.appendChild(empty);
    return section;
  }

  const list = document.createElement('div');
  list.className = 'backlinks-list';

  for (const item of backlinks) {
    const card = document.createElement('button');
    card.type = 'button';
    card.className = 'backlink-item';
    card.setAttribute('data-testid', `backlink-item-${item.source_document_id}`);

    const title = document.createElement('span');
    title.className = 'backlink-item-title';
    title.textContent = item.source_title;
    card.appendChild(title);

    if (item.snippet) {
      const snippet = document.createElement('span');
      snippet.className = 'backlink-item-snippet';
      snippet.textContent = item.snippet;
      card.appendChild(snippet);
    }

    card.addEventListener('click', () => {
      onOpenDocument(item.source_document_id, item.source_notebook_id);
    });

    list.appendChild(card);
  }

  section.appendChild(list);
  return section;
}
