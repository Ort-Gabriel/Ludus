-- Duas colunas para formatos que o esquema inicial não previa.
--
-- Esta é a primeira migration a rodar sobre bancos que já existem em aparelho,
-- com torneios reais dentro. Por isso as duas alterações são estritamente
-- aditivas: ALTER TABLE ... ADD COLUMN com valor padrão não reescreve linha
-- nenhuma, e é justamente por isso que as colunas são NOT NULL DEFAULT em vez
-- de anuláveis.

-- section agrupa confrontos de contextos diferentes dentro da mesma rodada.
-- A dupla eliminação vai colocar "Chave dos vencedores" e "Chave dos perdedores"
-- lado a lado; a fase de grupos, "Grupo A" e "Grupo B". Vazio nas rodadas
-- homogêneas, que é o caso de tudo que existe hoje.
ALTER TABLE matches ADD COLUMN section TEXT NOT NULL DEFAULT '';

-- planned_rounds é quantas rodadas o torneio terá ao todo.
-- No suíço as rodadas nascem uma a uma, então contar as linhas da tabela rounds
-- daria um total errado enquanto o torneio corre. Zero significa "não informado"
-- e faz o histórico voltar a contar as rodadas existentes, que é o comportamento
-- correto para os torneios criados antes desta coluna.
ALTER TABLE tournaments ADD COLUMN planned_rounds INTEGER NOT NULL DEFAULT 0;
