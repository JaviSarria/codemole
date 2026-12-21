package com.codemole.cfg;

import com.github.javaparser.StaticJavaParser;
import com.github.javaparser.ast.CompilationUnit;
import com.github.javaparser.ast.body.MethodDeclaration;
import com.github.javaparser.ast.expr.MethodCallExpr;
import com.github.javaparser.ast.stmt.BlockStmt;
import org.junit.jupiter.api.Test;

import java.util.ArrayList;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.assertEquals;

class CfgBuilderTest {
    @Test
    void recordsNestedCallsInExpressionEvaluationOrder() {
        assertCallsInOrder("outer(first(), second());", List.of("first", "second", "outer"));
    }

    @Test
    void recordsCallsInAssignmentAndConditionExpressions() {
        assertCallsInOrder("result = combine(load(), normalize());", List.of("load", "normalize", "combine"));
        assertCallsInOrder("if (ready(check())) { work(); }", List.of("check", "ready", "work"));
        assertCallsInOrder("Value value = create(configure());", List.of("configure", "create"));
        assertCallsInOrder("while (hasNext(fetch())) { consume(); }", List.of("fetch", "hasNext", "consume"));
    }

    private static void assertCallsInOrder(String statement, List<String> expected) {
        CompilationUnit unit = StaticJavaParser.parse("class Sample { void run() { " + statement + " } }");
        MethodDeclaration method = unit.findFirst(MethodDeclaration.class).orElseThrow();
        BlockStmt body = method.getBody().orElseThrow();
        Map<MethodCallExpr, String> callIds = new IdentityHashMap<>();
        Map<String, String> labels = new java.util.HashMap<>();
        int nextId = 0;
        for (MethodCallExpr call : method.findAll(MethodCallExpr.class)) {
            String id = "c" + nextId++;
            callIds.put(call, id);
            labels.put(id, call.getNameAsString());
        }

        Map<String, Object> cfg = new CfgBuilder("run", callIds).build(body.getStatements());
        List<String> actual = new ArrayList<>();
        for (Map<String, Object> block : blocks(cfg)) {
            for (Map<String, Object> call : statements(block)) {
                if ("call".equals(call.get("kind")) && call.containsKey("call_id")) {
                    actual.add(labels.get(call.get("call_id")));
                }
            }
        }
        assertEquals(expected, actual);
    }

    @SuppressWarnings("unchecked")
    private static List<Map<String, Object>> blocks(Map<String, Object> cfg) {
        return (List<Map<String, Object>>) cfg.get("blocks");
    }

    @SuppressWarnings("unchecked")
    private static List<Map<String, Object>> statements(Map<String, Object> block) {
        return (List<Map<String, Object>>) block.get("statements");
    }
}
