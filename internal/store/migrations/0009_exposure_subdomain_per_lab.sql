-- idx_exposures_subdomain (0002) impedia dois REGISTROS quaisquer de
-- compartilhar o mesmo valor de subdomain, em qualquer lab. Isso partia de
-- uma premissa errada: o endereço público de verdade é Hostname(subdomain,
-- slug) — subdomain com o slug do lab grudado — não o subdomain sozinho. Dois
-- labs do mesmo template (ex. web-owasp, que sempre declara subdomain "dvwa"
-- e "juice") sempre vão colidir nessa constraint, mesmo que o host final
-- (dvwa-<slugA> vs dvwa-<slugB>) nunca se repita.
--
-- Isso ficou escondido enquanto a publicação era manual (cada aluno digitava
-- um subdomínio à mão, raramente repetindo o de outro) e virou erro constante
-- assim que a criação de lab passou a publicar sozinha o expose_http do
-- template (todo lab do mesmo cenário tentando o mesmo literal) — confirmado
-- em produção: "duplicate key value violates unique constraint
-- idx_exposures_subdomain" a partir do segundo lab de cada template.
--
-- A regra que faz sentido é por lab: um mesmo lab não pode ter dois nós
-- disputando o mesmo subdomínio, mas dois labs diferentes podem, porque o
-- slug já desambigua o host final.
DROP INDEX idx_exposures_subdomain;
CREATE UNIQUE INDEX idx_exposures_subdomain ON exposures(lab_id, subdomain) WHERE subdomain IS NOT NULL;
