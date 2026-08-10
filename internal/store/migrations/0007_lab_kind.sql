-- Distingue um lab normal de um lab de teste, provisionado pelo editor de
-- cenários (fase 15) a partir de um rascunho ainda não publicado. TTL curto
-- e visibilidade só pro próprio instrutor já vêm de graça do modelo de posse
-- existente — esta coluna serve só pra badge na listagem do instrutor.

ALTER TABLE labs ADD COLUMN kind TEXT NOT NULL DEFAULT 'lab' CHECK (kind IN ('lab', 'test'));
